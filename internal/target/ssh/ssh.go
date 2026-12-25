// SPDX-License-Identifier: GPL-3.0-only

package ssh

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/errs"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
	"scampi.dev/scampi/internal/target/ctrmgr"
	"scampi.dev/scampi/internal/target/identity"
	"scampi.dev/scampi/internal/target/pkgmgr"
	"scampi.dev/scampi/internal/target/posix"
	"scampi.dev/scampi/internal/target/svcmgr"
)

const knownHostsFile = "~/.ssh/known_hosts"

type (
	SSH    struct{}
	Config struct {
		Host        string
		Port        int
		User        string
		Key         string
		Insecure    bool
		Timeout     string
		MaxSessions int
	}
)

func (SSH) Kind() string   { return "ssh" }
func (SSH) NewConfig() any { return &Config{} }
func (SSH) Create(ctx context.Context, ctl controller.Controller, tgt spec.DeclaredTarget) (target.Target, error) {
	cfg, ok := tgt.Config.(*Config)
	if !ok {
		return nil, errs.BUG("expected %T got %T", &Config{}, cfg)
	}

	timeout, err := time.ParseDuration(cfg.Timeout)
	if err != nil {
		return nil, InvalidTimeoutError{
			Value: cfg.Timeout,
			Span:  tgt.Fields["timeout"].Value,
			Err:   err,
		}
	}

	sshCfg, closeAgent, err := buildSSHConfig(ctx, ctl, cfg, timeout)
	if err != nil {
		_ = closeAgent()
		return nil, err
	}

	if !isHostResolvable(cfg.Host) {
		_ = closeAgent()
		return nil, NoSuchHostError{
			Host: cfg.Host,
			Span: tgt.Fields["host"].Value,
		}
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	client, err := dialWithRetry(ctx, addr, sshCfg)
	if err != nil {
		defer func() { _ = closeAgent() }()
		if ke, ok := errors.AsType[*knownhosts.KeyError](err); ok {
			if len(ke.Want) == 0 {
				return nil, UnknownKeyError{
					Err: err,
				}
			}
			return nil, KeyMismatchError{
				Known: toKnownKeys(ke.Want),
				Err:   err,
			}
		}

		if rk, ok := errors.AsType[*knownhosts.RevokedError](err); ok {
			return nil, KeyRevokedError{
				Revoked: toKnownKey(rk.Revoked),
				Err:     err,
			}
		}

		rootErr := errs.UnwrapAll(err)
		if strings.Contains(rootErr.Error(), "authenticate") {
			return nil, AuthError{
				Err: rootErr,
			}
		}

		return nil, ConnectionError{
			Host: cfg.Host,
			Port: cfg.Port,
			Err:  rootErr,
		}
	}

	// UseConcurrentWrites engages pkg/sftp's concurrent in-flight
	// write path; without it File.ReadFrom falls back to sequential
	// 32KB writes that bottleneck around 5 MB/s on LAN (#417). Safe
	// for our usage: we don't resume partial writes - a write error
	// fails the op, the caller never observes a half-written file.
	sftpClient, err := sftp.NewClient(client, sftp.UseConcurrentWrites(true))
	if err != nil {
		_ = closeAgent()
		_ = client.Close()
		return nil, SFTPSessionError{Err: err}
	}

	maxSessions := cfg.MaxSessions
	if maxSessions <= 0 {
		maxSessions = DefaultMaxSessions
	}

	sshTgt := &SSHTarget{
		config:     cfg,
		client:     client,
		sftp:       sftpClient,
		closeAgent: closeAgent,
	}
	sshTgt.pool = newShellPool(maxSessions, func() (*shellSession, error) {
		return openShellSession(client)
	})
	sshTgt.dialCount.Add(1)
	sshTgt.Runner = sshTgt.RunCommand
	sshTgt.Identity = identity.New()

	detectTarget(ctx, sshTgt)

	return sshTgt, nil
}

// detectTarget fills in platform, backends and escalation. One probe answers
// everything (#558); if it cannot run, each fact is read on its own, which
// costs the round trips but reaches the same answers.
func detectTarget(ctx context.Context, sshTgt *SSHTarget) {
	p, ok := probe(ctx, sshTgt)
	if !ok {
		detectSequentially(ctx, sshTgt)
		return
	}

	sshTgt.OSInfo.Platform = target.ParseKernel(p.kernel)
	if p.kernel == "Linux" && len(p.osRelease) > 0 {
		sshTgt.OSInfo = target.ResolveLinuxPlatform(p.osRelease)
	}
	sshTgt.PkgBackend = pkgmgr.Detect(sshTgt.OSInfo.Platform)

	detectCmd := p.codeRunner(ctx, sshTgt)
	sshTgt.SvcBackend = svcmgr.Detect(detectCmd)
	sshTgt.CtrBackend = ctrmgr.Detect(detectCmd)

	sshTgt.IsRoot = p.uid == "0"
	sshTgt.Escalate, sshTgt.EscalateReason = posix.DetectEscalation(
		ctx,
		p.commandRunner(sshTgt),
		sshTgt.IsRoot,
	)
}

func detectSequentially(ctx context.Context, sshTgt *SSHTarget) {
	// OS detection for package manager and platform-specific dispatch.
	if result, err := sshTgt.RunCommand(ctx, "uname -s"); err == nil {
		kernel := strings.TrimSpace(result.Stdout)
		sshTgt.OSInfo.Platform = target.ParseKernel(kernel)

		// Linux needs distro detection via /etc/os-release.
		if kernel == "Linux" {
			if osRelease, err := sshTgt.ReadFile(ctx, "/etc/os-release"); err == nil {
				sshTgt.OSInfo = target.ResolveLinuxPlatform(osRelease)
			}
		}
	}

	sshTgt.PkgBackend = pkgmgr.Detect(sshTgt.OSInfo.Platform)

	// Init system and container runtime detection.
	detectCmd := func(cmd string) (int, error) {
		result, err := sshTgt.RunCommand(ctx, cmd)
		if err != nil {
			return -1, err
		}
		return result.ExitCode, nil
	}
	sshTgt.SvcBackend = svcmgr.Detect(detectCmd)
	sshTgt.CtrBackend = ctrmgr.Detect(detectCmd)

	// Privilege escalation detection.
	if result, err := sshTgt.RunCommand(ctx, "id -u"); err == nil {
		sshTgt.IsRoot = strings.TrimSpace(result.Stdout) == "0"
	}
	sshTgt.Escalate, sshTgt.EscalateReason = posix.DetectEscalation(ctx, sshTgt.RunCommand, sshTgt.IsRoot)
}

func buildSSHConfig(
	ctx context.Context,
	ctl controller.Controller,
	c *Config,
	timeout time.Duration,
) (*ssh.ClientConfig, func() error, error) {
	var authMethods []ssh.AuthMethod
	closeAgent := func() error { return nil }

	// Try explicit key first
	if c.Key != "" {
		keyPath, err := expandTilde(c.Key)
		if err != nil {
			return nil, closeAgent, KeyReadError{Path: keyPath, Err: err}
		}
		key, err := ctl.ReadFile(ctx, keyPath)
		if err != nil {
			return nil, closeAgent, KeyReadError{Path: keyPath, Err: err}
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			_, _, _, _, pubErr := ssh.ParseAuthorizedKey(key)
			return nil, closeAgent, KeyParseError{
				Path:        keyPath,
				IsPublicKey: pubErr == nil,
				Err:         err,
			}
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	// Try SSH agent
	if sock, ok := ctl.LookupEnv("SSH_AUTH_SOCK"); ok {
		conn, err := net.Dial("unix", sock)
		if err == nil {
			ag := agent.NewClient(conn)
			authMethods = append(authMethods, ssh.PublicKeysCallback(ag.Signers))
			closeAgent = conn.Close
		}
	}

	if len(authMethods) == 0 {
		return nil, closeAgent, NoAuthMethodError{}
	}

	var hostKeyCallback ssh.HostKeyCallback
	if c.Insecure {
		hostKeyCallback = ssh.InsecureIgnoreHostKey()
	} else {
		khPath, _ := expandTilde(knownHostsFile)
		var err error
		hostKeyCallback, err = knownhosts.New(khPath)
		if err != nil {
			return nil, closeAgent, NoKnownHostsError{Path: khPath, Err: err}
		}
	}

	return &ssh.ClientConfig{
		User:            c.User,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCallback,
		Timeout:         timeout,
	}, closeAgent, nil
}

// dialWithRetry wraps ssh.Dial with bounded exponential backoff for
// transient failures: i/o timeouts, connection resets, unexpected
// EOFs. These are the failure shapes you get when sshd is at
// MaxStartups (it drops or resets the new connection without a clean
// rejection), when the network is briefly flaky, or when the server
// is mid-restart. Permanent failures - auth errors, wrong host,
// refused connection - propagate immediately so misconfig bails fast.
func dialWithRetry(ctx context.Context, addr string, sshCfg *ssh.ClientConfig) (*ssh.Client, error) {
	var client *ssh.Client
	op := func() error {
		c, err := ssh.Dial("tcp", addr, sshCfg)
		if err == nil {
			client = c
			return nil
		}
		if !isTransientDialError(err) {
			return backoff.Permanent(err)
		}
		return err
	}
	if err := backoff.Retry(op, backoff.WithContext(dialBackoff(), ctx)); err != nil {
		return nil, err
	}
	return client, nil
}

// dialBackoff returns a fresh exponential-backoff schedule for
// ssh.Dial. Slower than session-level backoff because network
// conditions take longer to clear; capped at ~30s total to avoid
// hanging the user on a misconfigured remote.
func dialBackoff() backoff.BackOff {
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = 1 * time.Second
	b.MaxInterval = 5 * time.Second
	b.Multiplier = 2.0
	b.RandomizationFactor = 0.5
	b.MaxElapsedTime = 30 * time.Second
	b.Reset()
	return b
}

// isTransientDialError tells retry-worthy network conditions apart
// from "this will never work, stop wasting the user's time" errors.
func isTransientDialError(err error) bool {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "i/o timeout"):
		return true
	case strings.Contains(msg, "connection reset"):
		return true
	case strings.Contains(msg, "EOF"):
		// Server dropped the connection - typical sshd MaxStartups
		// behavior. Worth a retry with backoff.
		return true
	}
	return false
}

func isHostResolvable(h string) bool {
	if _, _, err := net.ParseCIDR(h); err == nil {
		return true
	}

	if net.ParseIP(h) != nil {
		return true
	}

	if _, err := net.ResolveIPAddr("ip", h); err == nil {
		return true
	}

	return false
}

func expandTilde(p string) (string, error) {
	if p == "" {
		return "", nil
	}

	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		if p == "~" {
			return home, nil
		}
		return filepath.Join(home, p[2:]), nil
	}

	return p, nil
}
