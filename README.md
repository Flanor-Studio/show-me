<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/pixel-eye-dark.png">
    <img alt="Show Me" src="assets/pixel-eye-light.png" width="260">
  </picture>
  <p>
    <a href="https://go.dev/"><img alt="Built with Go" src="https://img.shields.io/badge/Go-00ADD8?logo=go&amp;logoColor=white"></a>
    <a href="https://github.com/Flanor-Studio/show-me/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/Flanor-Studio/show-me?logo=github"></a>
    <a href="https://github.com/Flanor-Studio/show-me/actions/workflows/ci.yml"><img alt="CI build status" src="https://github.com/Flanor-Studio/show-me/actions/workflows/ci.yml/badge.svg"></a>
    <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-blue"></a>
    <a href="#install"><img alt="OpenCode skill available" src="https://img.shields.io/badge/OpenCode-skill-000000?logo=opencode&amp;labelColor=000000&amp;logoColor=white"></a>
    <a href="#install"><img alt="Claude skill available" src="https://img.shields.io/badge/Claude-skill-D97757?logo=claude&amp;labelColor=9B482E&amp;logoColor=white"></a>
    <a href="#install"><img alt="Codex skill available" src="assets/codex-skill.svg"></a>
  </p>
</div>

Show Me turns agent work into offline HTML reports for reviewing screenshots, file diffs, and research findings.

![Show Me demo showing screenshot comparisons, a research report, and file diffs](assets/demo.gif)

## Install

Linux, macOS, or Git Bash

```sh
curl -fsSL https://raw.githubusercontent.com/Flanor-Studio/show-me/main/install.sh | sh
```

Windows PowerShell

```powershell
irm https://raw.githubusercontent.com/Flanor-Studio/show-me/main/install.ps1 | iex
```

Ask your agent to “use the show-me skill to review this session.” Run `showme browse` to reopen saved reports. Run `showme update` to upgrade the CLI and refresh the Show Me skills already installed for your user.

Use the [Show Me writing guidance](skills/show-me/SKILL.md#writing-for-fast-scanning) to keep text brief and choose the clearest format for each finding.

## Tab completion

The shell installer sets up completion for Bash, Fish, and Zsh. For an existing installation, run `showme completion --install` and open a new terminal. Bash discovers the installed script when `bash-completion` is enabled. For Zsh, add `fpath=(~/.zfunc $fpath)` to `~/.zshrc` before `compinit`.

Run the command for your shell to enable completion in your current session. You can also add it to your shell startup file.

| Shell | Command |
| --- | --- |
| Bash | `eval "$(showme completion bash)"` |
| Zsh (after `compinit`) | `eval "$(showme completion zsh)"` |
| Fish | `showme completion fish \| source` |
| PowerShell (`$PROFILE`) | `showme completion powershell \| Out-String \| Invoke-Expression` |

[Changelog](CHANGELOG.md) · [MIT License](LICENSE)
