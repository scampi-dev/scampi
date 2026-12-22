---
title: About
linkTitle: About
weight: 2
description: Why scampi exists, what makes it different, and what the declare, plan, check, apply workflow looks like.
type: docs
---

<style>
{{< glyph-font >}}
.mission {
  font-size: 1.25rem;
  font-weight: 500;
  line-height: 1.6;
  border-left: 4px solid var(--primary-color, #3b82f6);
  padding-left: 1rem;
  margin: 2rem 0;
}
.term {
  border-radius: 8px;
  padding: 1rem 1.25rem;
  font-family: 'NerdSymbols', 'SF Mono', 'Cascadia Code', 'Fira Code', monospace;
  font-size: 0.82rem;
  line-height: 1.35;
  overflow-x: auto;
  margin: 0.75rem 0;
  white-space: pre;
  background: #fbf1c7;
  color: #3c3836;
}
.term .cmd { color: #3c3836;                    }
.term .g   { color: #79740e;                    }
.term .gd  { color: #79740e; opacity: 0.65;     }
.term .y   { color: #b57614;                    }
.term .r   { color: #9d0006;                    }
.term .b   { color: #076678;                    }
.term .bb  { color: #076678; font-weight: bold; }
.term .c   { color: #427b58; opacity: 0.8;      }
.term .d   { color: #928374;                    }
.term .m   { color: #8f3f71; opacity: 0.8;      }
.term .mb  { color: #8f3f71; font-weight: bold; }
:root.dark .term {
  background: #282828;
  color: #ebdbb2;
}
:root.dark .term .cmd { color: #ebdbb2;                    }
:root.dark .term .g   { color: #b8bb26;                    }
:root.dark .term .gd  { color: #b8bb26; opacity: 0.65;     }
:root.dark .term .y   { color: #fabd2f;                    }
:root.dark .term .r   { color: #fb4934;                    }
:root.dark .term .b   { color: #83a598;                    }
:root.dark .term .bb  { color: #83a598; font-weight: bold; }
:root.dark .term .c   { color: #8ec07c; opacity: 0.8;      }
:root.dark .term .d   { color: #928374;                    }
:root.dark .term .m   { color: #d3869b; opacity: 0.8;      }
:root.dark .term .mb  { color: #d3869b; font-weight: bold; }
.term-label {
  font-size: 0.78rem;
  font-weight: 600;
  color: #888;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  margin-top: 1.5rem;
  margin-bottom: 0.25rem;
}
</style>

## Mission

<div class="mission">

Scampi exists so you can describe your infrastructure once, in a real
language, and trust that reality will match — today, tomorrow, and after
the next reboot.

</div>

## The elevator pitch

You have servers. They need packages installed, config files in the right
place, services running, firewall rules set, containers launched. Today you
do it with a mix of shell scripts, YAML playbooks, and crossing your
fingers.

**scampi replaces all of that with one config file.**

```scampi
module main

import "std"
import "std/ssh"
import "std/posix"

let web = ssh.target { name = "web", host = "app.example.com", user = "deploy" }

std.deploy(name = "webserver", targets = [web]) {
  posix.pkg {
    packages = ["nginx", "certbot"]
    source   = posix.system {}
  }

  posix.copy {
    src   = posix.file { path = "./nginx.conf" }
    dest  = "/etc/nginx/nginx.conf"
    perm  = "0644", owner = "root", group = "root"
  }

  posix.service { name = "nginx", state = posix.ServiceState.running, enabled = true }
  posix.firewall { port = 80 }
  posix.firewall { port = 443 }
}
```

That's it. That's a production webserver config. Run `scampi apply` and
the machine converges to that state. Run it again — nothing happens,
because it's already correct.

### What makes it different

**It's a real language, not YAML.** scampi has its own configuration
language — statically typed, with declarative struct-literal syntax for
steps and a real type system for everything else. You get variables,
functions, loops, conditionals, modules, and link-time validation
without the "is this a string or a boolean" surprises of YAML. No
templating nightmares. No looping over included files just to repeat a
task.

**Batteries included.** Packages, files, templates, services, containers,
firewall rules, symlinks, archives, mounts — it's all built in.
No plugin ecosystems to navigate, no modules to install, version-pin,
and pray haven't been abandoned. One binary, everything works.

**No agents.** No daemons, no control plane, no coordination service.
Scampi runs locally or connects over SSH, does its thing, and leaves.
No residual runtime, no background process, no scheduled pull.

**Actually idempotent.** Every operation checks before it acts. Scampi
doesn't "run a script and hope" — it inspects current state, computes a
diff, and only touches what's wrong. The check/apply cycle is the core
abstraction, not an afterthought bolted onto shell commands.

**Immediate convergence.** When `scampi apply` finishes, the target is in
the declared state. Not eventually, not after a reconciliation loop, not
when a controller gets around to it. Right now, confirmed, done.

**Local or remote, same config.** A target can be your local machine or
a remote host over SSH. The same check/apply convergence model works
either way — write the config once, point it at whatever you're
converging. Connection and escalation are the target's job, not
something you wire up per-step.

**Errors that teach.** When something's wrong in your config, scampi
doesn't dump a stack trace and wish you luck. It tells you what's wrong,
shows you what the correct syntax looks like using your own values, and
guides you to a working config one error at a time.

**Testable without deploying.** Most infra tools' idea of testing is
"apply it and see what breaks." Scampi has a built-in test framework with
mock targets that run in milliseconds — no containers, no cloud accounts,
no YAML scaffolding. Write a `*_test.scampi` file, assert on the outcome,
done.

### The workflow

```mermaid
flowchart LR
    A["<b>DECLARE</b><br/>write config"] --> B["<b>PLAN</b><br/>what will happen"]
    B --> C["<b>CHECK</b><br/>what needs to change"]
    C --> D["<b>APPLY</b><br/>converge"]
    D -->|"run again"| C

    style A stroke:#c678dd,stroke-width:2px
    style B stroke:#61afef,stroke-width:2px
    style C stroke:#e5c07b,stroke-width:2px
    style D stroke:#73c991,stroke-width:2px
```

### See it in action

Here's the full cycle on a simple config that creates directories, copies a
file, and sets up a symlink.

```scampi {filename="demo.scampi"}
module main

import "std"
import "std/local"
import "std/posix"

let machine = local.target { name = "my-machine" }

std.deploy(name = "demo", targets = [machine]) {
  posix.dir { desc = "demo root", path = "/tmp/scampi-demo", perm = "0755" }
  posix.dir { desc = "release v1", path = "/tmp/scampi-demo/releases/v1", perm = "0755" }

  posix.copy {
    desc  = "release readme"
    src   = std.inline { content = "welcome to scampi\n" }
    dest  = "/tmp/scampi-demo/releases/v1/README"
    perm  = "0644", owner = "root", group = "root"
  }

  posix.symlink {
    desc   = "current release"
    target = "/tmp/scampi-demo/releases/v1"
    link   = "/tmp/scampi-demo/current"
  }
}
```

<div class="term-label">1. Plan — see the execution structure</div>
<div class="term"><span class="cmd">$ scampi plan demo.scampi -v</span>
<span class="m">┌─┬</span><span class="mb"> execution plan: demo › my-machine</span>
<span class="m">│</span><span class="c"> ┏━┯ [1] dir › demo root</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">└─dir</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">  └─ensure_mode</span>
<span class="m">│</span><span class="c"> ■</span>
<span class="m">│</span><span class="c"> ┏━┯ [2] dir › release v1</span>           <span class="d">← [1]</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">└─dir</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">  └─ensure_mode</span>
<span class="m">│</span><span class="c"> ■</span>
<span class="m">│</span><span class="c"> ┏━┯ [3] copy › release readme</span>      <span class="d">← [1, 2]</span>  <span class="d">╮ ⏸</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">└─copy_file</span>                                <span class="d">│</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">  ├─ensure_owner</span>                           <span class="d">│</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">  └─ensure_mode</span>                            <span class="d">│</span>
<span class="m">│</span><span class="c"> ■</span>                                            <span class="d">│</span>
<span class="m">│</span><span class="c"> ┏━┯ [4] symlink › current release</span>  <span class="d">← [2, 1]</span>  <span class="d">│</span>
<span class="m">│</span> <span class="c">┇ </span><span class="d">└─symlink</span>                                  <span class="d">│</span>
<span class="m">│</span><span class="c"> ■</span>                                            <span class="d">╯</span>
<span class="m">└─■</span>
</div>

<p style="font-size: 0.78rem; color: #7f848e; line-height: 1.5; margin: 0.5rem 0 1rem;">
[2] creates a subdirectory of [1], so it runs after [1]. The copy [3]
and the symlink [4] both need those directories but not each other, so
scampi runs them together — that's the bracket down the right-hand
side. Within a step, ops form their own dependency graph — a DAG
(directed, acyclic), the same shape as the steps in the plan above: the
copy writes the file first, then sets permissions and ownership at the
same time.
</p>

<div class="term-label">2. Check — inspect what would change (yellow = needs change)</div>
<div class="term"><span class="cmd">$ scampi check demo.scampi -vv</span>
<span class="y">  󰏫 [1] dir › demo root</span>
      <span class="d">├─</span> <span class="d">dir          state  (absent) → directory</span>
      <span class="d">└─</span> <span class="d">ensure_mode  perm   (absent) → -rwxr-xr-x</span>
<span class="y">  󰏫 [2] dir › release v1</span>
      <span class="d">├─</span> <span class="d">dir          state  (absent) → directory</span>
      <span class="d">└─</span> <span class="d">ensure_mode  perm   (absent) → -rwxr-xr-x</span>
<span class="y">  󰏫 [3] copy › release readme</span>
      <span class="d">├─</span> <span class="d">ensure_mode   perm         (absent) → -rw-r--r--</span>
      <span class="d">└─</span> <span class="d">ensure_owner  owner:group  (absent) → root:root</span>
<span class="y">  󰏫 [4] symlink › current release</span>
<span class="y">done: 4 would change</span>
</div>

<div class="term-label">3. Apply — converge</div>
<div class="term"><span class="cmd">$ scampi apply demo.scampi</span>
<span class="y">  󰏫 [1] dir › demo root</span>
<span class="y">  󰏫 [2] dir › release v1</span>
<span class="y">  󰏫 [3] copy › release readme</span>
<span class="y">  󰏫 [4] symlink › current release</span>
<span class="y">done: 4 changed</span>
</div>

<div class="term-label">4. Check again — everything green</div>
<div class="term"><span class="cmd">$ scampi check demo.scampi -v</span>
<span class="g">  󰄬 [1] dir › demo root</span>
<span class="g">  󰄬 [2] dir › release v1</span>
<span class="g">  󰄬 [3] copy › release readme</span>
<span class="g">  󰄬 [4] symlink › current release</span>
<span class="g">done: 0 would change</span>
</div>

That last block is the whole point. Run it tomorrow, run it after someone
manually pokes at the server, run it after a reboot — same result.

### Reading the output

Colors are semantic, not decorative. Run `scampi legend` for the full
reference — here's the short version:

<div class="term"><span class="cmd">$ scampi legend</span>
<span class="d">STATE</span>

  <span class="y">󰏫</span>  change  system state was modified
  <span class="g">󰄬</span>  ok      already correct, no change needed
  <span class="d">󰐊</span>  exec    operation executed
  <span class="y">󰀦</span>  warn    non-fatal issue
  <span class="r">󰅖</span>  error   operation failed
  <span class="r">󰚌</span>  fatal   unrecoverable failure

<span class="d">PLAN</span>

  <span class="m">┌─┬ ··· └─■</span>       plan boundary (wraps entire execution)
  <span class="m">│</span>                 plan rail (steps listed inside)

  <span class="c">┏━┯ [1] copy</span>      step start (step with ops)
  <span class="c">┇</span> <span class="d">├─ copy_file</span>    op branch
  <span class="c">┇</span> <span class="d">└─ ensure_mode</span>  op branch (last)
  <span class="c">■</span>                 step end

  <span class="d">•</span>  [2] symlink    collapsed step (default verbosity)

  <span class="d">← [N, ...]</span>        depends on step N (must complete first)
  <span class="d">╮</span>                 parallel execution group
  <span class="d">│</span>
  <span class="d">╯</span>
  <span class="d">⏸</span>                 group boundary (engine waits for all)
</div>

Colors carry the same meaning everywhere: yellow is change, green is
correct, red is failure, blue marks engine and deploy boundaries,
magenta is plan structure, cyan is step context, and dim is detail that
only appears at higher verbosity.

## See it for yourself

Browse the [Examples]({{< relref "examples" >}}) to see what a config
looks like and which steps are available, then [install]({{< relref
"get" >}}) and run one against your local machine.
