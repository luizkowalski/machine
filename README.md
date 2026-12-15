# Kowa's Dotfiles

## Setup

### Fresh machine

This setup targets an Apple Silicon Mac. Install the [Xcode Command Line
Tools](https://developer.apple.com/library/archive/technotes/tn2339/_index.html)
and finish its installer before continuing:

```sh
xcode-select --install
```

Install standalone [mise](https://mise.jdx.dev/installing-mise.html), then [Homebrew](https://docs.brew.sh/Installation):

```sh
curl https://mise.run | sh
export PATH="$HOME/.local/bin:$PATH"
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
```

Clone and bootstrap the appropriate profile:

```sh
git clone https://github.com/luizkowalski/dotfiles ~/Projects/dotfiles
cd ~/Projects/dotfiles
mise trust
mise -E home bootstrap
```

Use `home` or `work` consistently in the commands below.

### Global agent skills

Bootstrap links `~/.agents/.skill-lock.json` to `agents/skill-lock.json`.
Commit and push changes to that file after adding or removing global skills.

On a fresh machine, bootstrap restores the lockfile. To download the skills,
review and run the commands printed below. They install the current versions
from each source. Plain `npx skills install` reads a separate project lockfile.

```sh
jq -r '.skills | to_entries | group_by(.value.source)[] |
  ["npx", "skills", "add", .[0].value.source, "-g", "-y", "--skill", .[].key] | @sh' agents/skill-lock.json
```

## Day-to-day use

Inspect the current machine without changing it:

```sh
mise -E home bootstrap status             # show all managed state
mise -E home bootstrap status --missing   # exit 1 when anything has drifted
mise -E home bootstrap plan               # show the changes mise would make
mise -E home bootstrap plan --detailed-exitcode
```

`plan --detailed-exitcode` exits 0 when the machine is in sync, 2 when it
would make changes, and 1 on errors.

Converge the declarative state without running the custom macOS task:

```sh
mise -E home bootstrap --skip task
```

Run the complete setup, including the macOS task:

```sh
mise -E home bootstrap
```

The macOS task enables Touch ID for `sudo` in Ghostty and other terminals.
It may ask for your Mac password on the first run. The setting survives
macOS updates, and repeated runs preserve existing sudo rules.

Refresh package metadata and managed repositories while converging:

```sh
mise -E home bootstrap --update
```

Inspect or apply one part at a time:

```sh
mise -E home bootstrap packages status
mise -E home bootstrap repos status
mise -E home bootstrap dotfiles status
mise -E home bootstrap macos defaults status

mise -E home bootstrap packages apply
mise -E home bootstrap repos apply
mise -E home bootstrap dotfiles apply
mise -E home bootstrap macos defaults apply
```

Add and immediately install Homebrew packages from the repository root:

```sh
mise bootstrap packages use brew:jq
mise bootstrap packages use brew-cask:firefox
mise bootstrap packages use brew:jq brew-cask:firefox # multiple packages
```

The command writes the packages to the shared `mise.toml`. Homebrew versions
such as `postgresql@17` are part of the package name:

```sh
mise bootstrap packages use brew:postgresql@17
```

Preview without changing the config or installing anything:

```sh
mise bootstrap packages use --dry-run brew:jq
```

Preview an individual part by adding `--dry-run` to its `apply` command.
For example:

```sh
mise -E home bootstrap dotfiles apply --dry-run --verbose
mise -E home bootstrap macos defaults apply --dry-run
```

Check for and install newer versions of mise-managed development tools:

```sh
mise -E home upgrade --dry-run
mise -E home upgrade
```

### Existing machines

Mise accepts Homebrew-owned casks with valid metadata and one installed version
as installed. Homebrew keeps ownership; use `brew` to update or remove them.
You do not need to uninstall them before bootstrap.

Mise does not update dirty managed repositories. Clean those repositories
before an update. Preview the migration first; existing files at dotfile
targets may require the one-time force flag:

```sh
mise -E home bootstrap --dry-run --force-dotfiles
mise -E home bootstrap --force-dotfiles
```

## Optional setup

SSH keys require an installed and unlocked Bitwarden CLI:

```sh
mise run ssh
```

Build and install the bulb controller with:

```sh
mise run bulb
```

Mise can read tap Ruby definitions when tap API metadata is absent. It also
supports selected cask lifecycle hooks and installer packages. See the
[current Homebrew support](https://mise.jdx.dev/bootstrap/packages/brew.html).
The optional casks `st0012/cctop/cctop`, `steipete/tap/codexbar`, `macfuse`,
and `ngrok` have not been reverified with this setup. Check each cask before
adding it; use Homebrew if mise reports an unsupported operation.

Mise does not implement `brew services`; with Homebrew available, start
the optional services with:

```sh
brew services start libvirt
brew services start valkey
```
