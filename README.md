# jvm

A Java version manager for Windows. Install JDKs from several distributions,
switch between them per terminal, and pin a version per project.

- A single `jvm.exe`. No administrator rights and no developer mode needed.
- Downloads are verified against the published checksum.
- Windows x64 only. Automatic switching needs PowerShell 7.

## Install

1. Download `jvm.exe` from the
   [latest release](https://github.com/JoseVRueda/jvm/releases/latest) and put
   it in a folder of its own, for example `%LOCALAPPDATA%\Programs\jvm`.
2. Add that folder to your `Path`: search Windows for *Edit environment
   variables for your account*.
3. Open a new terminal and run `jvm --version`.

The executable is not signed, so Windows SmartScreen may warn about it. Each
release includes `jvm.exe.sha256`; compare it with
`Get-FileHash jvm.exe -Algorithm SHA256`.

With Go installed you can build it instead:

```powershell
go install github.com/JoseVRueda/jvm@latest
```

## Set up your terminal

`jvm use` needs this line in your PowerShell profile:

```powershell
jvm env --use-on-cd | Out-String | Invoke-Expression
```

To open the profile, creating it if it does not exist:

```powershell
if (-not (Test-Path $PROFILE)) { New-Item -ItemType File -Force $PROFILE }
notepad $PROFILE
```

## Quick start

```powershell
jvm install 21          # Temurin 21
jvm install zulu@17     # Zulu 17
jvm default 21          # what new terminals start on
jvm use zulu@17         # only this terminal
java -version
```

## Pin a version per project

Put a `.java-version` file in the project folder:

```powershell
Set-Content .java-version 21
```

With `--use-on-cd`, entering that folder or one below it switches the terminal
to that version. Leaving the folder keeps it. The version must already be
installed: run `jvm install` in the folder to get it. Without `--use-on-cd`, run
`jvm use`.

## IDEs and other programs

Programs that do not start from your terminal, such as IDEs, read the
environment variables of your user. To point them to the default version, run:

```powershell
jvm setup
```

It shows what it will change and asks first. It sets your user `JAVA_HOME`,
adds the default JDK to your user `Path`, and saves the previous values in
`%LOCALAPPDATA%\jvm\backups`. After that, `jvm default` is enough to change the
version; restart the program to pick it up.

It never changes the system `Path`. If another Java is there (the Oracle
installer adds one), it wins over yours in CMD and IDEs. `jvm doctor` finds it
and explains how to remove it.

## Commands

| Command | What it does |
|---|---|
| `jvm distros` | List the available distributions |
| `jvm ls-remote [version]` | List the versions that can be installed (`--distro`, `--lts`, `--all`) |
| `jvm lts` | List the long-term support versions (`--distro`) |
| `jvm install [version]` | Download and install a JDK |
| `jvm use [version]` | Switch this terminal |
| `jvm default <version>` | Set the version that new terminals and IDEs start on |
| `jvm ls` | List the installed versions; `*` marks the active one |
| `jvm current` | Show the active version |
| `jvm uninstall <version>` | Remove a JDK (`--force` if it is the default) |
| `jvm env` | Print the script for your profile (`--use-on-cd`) |
| `jvm setup` | Point your user `JAVA_HOME` and `Path` to the default version |
| `jvm doctor` | Find what keeps the right Java from being used |

Without an argument, `install` and `use` read `.java-version`.

### Versions

| Written as | Means |
|---|---|
| `21` | The newest 21 |
| `21.0.5` | The newest 21.0.5 |
| `temurin@21.0.5+11` | That exact build |
| `lts` | The newest long-term support version |
| `latest` | The newest version |
| `zulu@21` | The newest 21 from Zulu |

Without a distribution, **Temurin** is used. That also applies to `use`: with
only Zulu 17 installed, ask for `zulu@17`, not `17`.

For `use` and `default`, "newest" means the newest installed.

## Checksums

Some distributions publish no checksum that `jvm` can check. It then refuses to
install unless you pass `--allow-unverified`. A checksum that does not match
always stops the installation.

## Where things are

Everything is in `%LOCALAPPDATA%\jvm`; set `JVM_DIR` to use another folder.
The JDK catalog comes from the
[Foojay Disco API](https://github.com/foojayio/discoapi) and is cached for 24
hours; `JVM_API_URL` replaces its address. `ls`, `use` and `default` work
offline.

## Removing jvm

1. If you ran `jvm setup`, restore your `JAVA_HOME` and `Path` from the oldest
   file in `%LOCALAPPDATA%\jvm\backups`.
2. Remove the `jvm env` line from your profile.
3. Delete `%LOCALAPPDATA%\jvm` and the folder with `jvm.exe`.

## Development

```powershell
go test ./...
go vet ./...
gofmt -l .
```

Pushing a tag such as `v0.1.0` runs the tests and publishes a release with
`jvm.exe`.

## License

[MIT](LICENSE)
