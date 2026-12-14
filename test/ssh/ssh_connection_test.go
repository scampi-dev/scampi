// SPDX-License-Identifier: GPL-3.0-only

package ssh

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
	"scampi.dev/scampi/internal/target/ssh"
	"scampi.dev/scampi/test/harness"
)

// Connection Tests
// -----------------------------------------------------------------------------

func Test_SSH_ConnectsAndDetectsCapabilities(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	// Verify capabilities (at minimum POSIX; Pkg may also be present)
	caps := tgt.Capabilities()
	if caps&capability.POSIX != capability.POSIX {
		t.Errorf("Expected at least POSIX capabilities, got %s", caps)
	}
}

func Test_SSH_RejectsWrongKey(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	// Generate a different key
	wrongKey := harness.GenerateTempKey(t)
	defer func() { _ = os.Remove(wrongKey) }()

	ctl := controller.NewMem()
	ctl.Files[wrongKey], _ = os.ReadFile(wrongKey)

	sshType := ssh.SSH{}
	cfg := &ssh.Config{
		Host:     env.Host,
		Port:     env.Port,
		User:     env.User,
		Key:      wrongKey,
		Insecure: true,
		Timeout:  "5s",
	}

	_, err := sshType.Create(t.Context(), ctl, spec.DeclaredTarget{
		Config: cfg,
		Fields: map[string]spec.FieldSpan{
			"host": {Value: spec.Span{}},
		},
	})

	if err == nil {
		t.Fatal("Expected auth error, got nil")
	}

	var authErr ssh.AuthError
	if !errors.As(err, &authErr) {
		t.Errorf("Expected AuthError, got %T: %v", err, err)
	}
}

func Test_SSH_ErrorsOnUnknownHost(t *testing.T) {
	// Need a valid key to get past auth method check
	keyPath := harness.GenerateTempKey(t)
	defer func() { _ = os.Remove(keyPath) }()

	ctl := controller.NewMem()
	ctl.Files[keyPath], _ = os.ReadFile(keyPath)

	sshType := ssh.SSH{}
	cfg := &ssh.Config{
		Host: "nonexistent.invalid",
		Port: 22,
		User: "nobody",
		// Non-language construction: the stub defaults don't apply here,
		// so timeout must be explicit.
		Timeout:  "5s",
		Key:      keyPath,
		Insecure: true,
	}

	_, err := sshType.Create(t.Context(), ctl, spec.DeclaredTarget{
		Config: cfg,
		Fields: map[string]spec.FieldSpan{
			"host": {Value: spec.Span{}},
		},
	})

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	var hostErr ssh.NoSuchHostError
	if !errors.As(err, &hostErr) {
		t.Errorf("Expected NoSuchHostError, got %T: %v", err, err)
	}
}

func Test_SSH_RejectsInvalidTimeout(t *testing.T) {
	sshType := ssh.SSH{}
	cfg := &ssh.Config{
		Host:     "localhost",
		Port:     22,
		User:     "nobody",
		Timeout:  "not-a-duration",
		Insecure: true,
	}

	_, err := sshType.Create(t.Context(), controller.NewMem(), spec.DeclaredTarget{
		Config: cfg,
		Fields: map[string]spec.FieldSpan{
			"timeout": {Value: spec.Span{Filename: "test.scampi", StartLine: 5}},
		},
	})

	if err == nil {
		t.Fatal("Expected error for invalid timeout, got nil")
	}

	var timeoutErr ssh.InvalidTimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("Expected InvalidTimeoutError, got %T: %v", err, err)
	}

	if timeoutErr.Value != "not-a-duration" {
		t.Errorf("Expected value %q, got %q", "not-a-duration", timeoutErr.Value)
	}

	if timeoutErr.Span.StartLine != 5 {
		t.Errorf("Expected source line 5, got %d", timeoutErr.Span.StartLine)
	}
}

func Test_SSH_RejectsPublicKeyAsPrivate(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	// Try to use the public key as the private key
	pubKey := env.KeyPath + ".pub"
	ctl := controller.NewMem()
	ctl.Files[pubKey], _ = os.ReadFile(pubKey)

	sshType := ssh.SSH{}
	cfg := &ssh.Config{
		Host:     env.Host,
		Port:     env.Port,
		User:     env.User,
		Key:      pubKey,
		Insecure: true,
		Timeout:  "5s",
	}

	_, err := sshType.Create(t.Context(), ctl, spec.DeclaredTarget{
		Config: cfg,
		Fields: map[string]spec.FieldSpan{
			"host": {Value: spec.Span{}},
		},
	})

	if err == nil {
		t.Fatal("Expected error using public key, got nil")
	}

	var parseErr ssh.KeyParseError
	if !errors.As(err, &parseErr) {
		t.Fatalf("Expected KeyParseError, got %T: %v", err, err)
	}

	if !parseErr.IsPublicKey {
		t.Error("Expected IsPublicKey=true")
	}
}

// SFTP Operation Tests
// -----------------------------------------------------------------------------

// Test_SSH_MatchesKnownDigest exercises the real digest path against a real
// host, which the mem target cannot: whether sha256sum / shasum / openssl is
// present, and whether the chosen tool's output parses, is a property of the
// host rather than of the code (#557).
func Test_SSH_MatchesKnownDigest(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	path := "/tmp/test-digest.txt"
	if err := tgt.WriteFile(ctx, path, []byte("hello")); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	defer func() { _ = tgt.Remove(ctx, path) }()

	got, err := tgt.FileDigest(ctx, path)
	if err != nil {
		t.Fatalf("FileDigest: %v", err)
	}
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got != want {
		t.Errorf("digest: got %q, want %q", got, want)
	}
}

// Test_SSH_ReportsMissingDigestPath keeps absent distinguishable from empty.
// Returning "" for a missing file would read as a digest mismatch and send
// copy down the write path on every run.
func Test_SSH_ReportsMissingDigestPath(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	if _, err := tgt.FileDigest(t.Context(), "/tmp/does-not-exist-digest"); err == nil {
		t.Fatal("expected an error for a missing path")
	}
}

func Test_SSH_RoundTripsFileContent(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	path := "/tmp/test-readwrite.txt"
	content := []byte("hello from ssh test")

	// Write file
	if err := tgt.WriteFile(ctx, path, content); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	// Read back
	got, err := tgt.ReadFile(ctx, path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}

	if string(got) != string(content) {
		t.Errorf("Content mismatch: got %q, want %q", got, content)
	}

	// Cleanup
	if err := tgt.Remove(ctx, path); err != nil {
		t.Errorf("Remove failed: %v", err)
	}
}

func Test_SSH_ReadFileReturnsErrNotExist(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	_, err := tgt.ReadFile(ctx, "/nonexistent/file")

	if err == nil {
		t.Fatal("Expected error for nonexistent file")
	}

	if !errors.Is(err, target.ErrNotExist) {
		t.Errorf("Expected ErrNotExist, got %v", err)
	}
}

func Test_SSH_StatReportsSizeAndType(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	path := "/tmp/test-stat.txt"
	content := []byte("stat test content")

	// Create file
	if err := tgt.WriteFile(ctx, path, content); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	defer func() { _ = tgt.Remove(ctx, path) }()

	// Stat
	info, err := tgt.Stat(ctx, path)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	if info.Size() != int64(len(content)) {
		t.Errorf("Size mismatch: got %d, want %d", info.Size(), len(content))
	}

	if info.IsDir() {
		t.Error("Expected file, got directory")
	}
}

func Test_SSH_StatReturnsErrNotExist(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	_, err := tgt.Stat(ctx, "/nonexistent/file")

	if err == nil {
		t.Fatal("Expected error for nonexistent file")
	}

	if !errors.Is(err, target.ErrNotExist) {
		t.Errorf("Expected ErrNotExist, got %v", err)
	}
}

func Test_SSH_ChmodSetsMode(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	path := "/tmp/test-chmod.txt"

	// Create file with initial mode
	if err := tgt.WriteFile(ctx, path, []byte("chmod test")); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	defer func() { _ = tgt.Remove(ctx, path) }()

	// Change mode
	if err := tgt.Chmod(ctx, path, 0o755); err != nil {
		t.Fatalf("Chmod failed: %v", err)
	}

	// Verify
	info, err := tgt.Stat(ctx, path)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	got := info.Mode().Perm()
	if got != 0o755 {
		t.Errorf("Mode mismatch: got %o, want %o", got, 0o755)
	}
}

// Symlink Tests
// -----------------------------------------------------------------------------

func Test_SSH_SymlinkCreatesAndResolves(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	targetPath := "/tmp/test-symlink-target.txt"
	linkPath := "/tmp/test-symlink-link"

	// Create target file
	if err := tgt.WriteFile(ctx, targetPath, []byte("target content")); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	defer func() { _ = tgt.Remove(ctx, targetPath) }()

	// Create symlink
	if err := tgt.Symlink(ctx, targetPath, linkPath); err != nil {
		t.Fatalf("Symlink failed: %v", err)
	}
	defer func() { _ = tgt.Remove(ctx, linkPath) }()

	// Verify with Lstat
	info, err := tgt.Lstat(ctx, linkPath)
	if err != nil {
		t.Fatalf("Lstat failed: %v", err)
	}

	if info.Mode()&fs.ModeSymlink == 0 {
		t.Error("Expected symlink, got regular file")
	}

	// Verify Readlink
	dest, err := tgt.Readlink(ctx, linkPath)
	if err != nil {
		t.Fatalf("Readlink failed: %v", err)
	}

	if dest != targetPath {
		t.Errorf("Readlink mismatch: got %q, want %q", dest, targetPath)
	}
}

// Ownership Tests
// -----------------------------------------------------------------------------

func Test_SSH_HasUserFindsByNameAndUID(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()

	// testuser exists in container
	if !tgt.HasUser(ctx, "testuser") {
		t.Error("Expected testuser to exist")
	}

	// nonexistent user
	if tgt.HasUser(ctx, "nonexistentuser123") {
		t.Error("Expected nonexistentuser123 to not exist")
	}

	// numeric uid should work
	if !tgt.HasUser(ctx, "1000") {
		t.Error("Expected uid 1000 to exist")
	}
}

func Test_SSH_HasGroupFindsByNameAndGID(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()

	// testgroup exists in container
	if !tgt.HasGroup(ctx, "testgroup") {
		t.Error("Expected testgroup to exist")
	}

	// nonexistent group
	if tgt.HasGroup(ctx, "nonexistentgroup123") {
		t.Error("Expected nonexistentgroup123 to not exist")
	}

	// numeric gid should work
	if !tgt.HasGroup(ctx, "1000") {
		t.Error("Expected gid 1000 to exist")
	}
}

func Test_SSH_GetOwnerReturnsUserAndGroup(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()

	// Check owner of testuser's home directory
	owner, err := tgt.GetOwner(ctx, "/home/testuser")
	if err != nil {
		t.Fatalf("GetOwner failed: %v", err)
	}

	if owner.User != "testuser" {
		t.Errorf("Expected user=testuser, got %s", owner.User)
	}

	if owner.Group != "testgroup" {
		t.Errorf("Expected group=testgroup, got %s", owner.Group)
	}
}

func Test_SSH_WritesFilesAsConnectingUser(t *testing.T) {
	env, cleanup := harness.SetupSSHTestEnv(t)
	defer cleanup()

	tgt := harness.ConnectSSH(t, env)
	defer tgt.Close()

	ctx := t.Context()
	path := "/tmp/test-chown.txt"

	// Create file (owned by testuser since we're connected as testuser)
	if err := tgt.WriteFile(ctx, path, []byte("chown test")); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	defer func() { _ = tgt.Remove(ctx, path) }()

	// Get initial owner
	initial, err := tgt.GetOwner(ctx, path)
	if err != nil {
		t.Fatalf("GetOwner failed: %v", err)
	}

	if initial.User != "testuser" {
		t.Errorf("Expected initial user=testuser, got %s", initial.User)
	}

	// Note: Changing ownership to a different user requires root.
	// testuser can only chown to themselves, so we just verify the current ownership works.
}
