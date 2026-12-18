<br/>
<div align="center">
    <a href="https://www.buildwithfern.com/?utm_source=github&utm_medium=readme&utm_campaign=docs-starter-openapi&utm_content=logo">
    <img src="https://res.cloudinary.com/dycvts6vp/image/upload/v1723671980/ampersand-logo-black_fwzpfw.svg#gh-dark-mode-only" height="50" align="center" alt="Ampersand logo" >
    </a>
<br/>
</div>

## Ampersand CLI

This is the main repo for `amp` CLI mentioned in the docs: https://docs.withampersand.com/cli/overview

### Local development

#### First Time Set Up

1. Download Taskfile by following the instructions at: <https://taskfile.dev/installation/>

2. Run the following command from the root of the repo to build the CLI, this will create an executable file called `amp` in the bin folder.

```
task build
```

Create a symlink in `/usr/local/bin` that points to this executable. Run this command from the root of the repo. This command names the symlinked executable `lamp`, which stands for `local amp`, in order the differentiate between the local and production versions of the amp CLI, so that you can have both running on your computer. But you can feel free to name it anything you want.

```
sudo ln -s $PWD/bin/amp /usr/local/bin/lamp
```

You can test if this worked by running the following:

```
which lamp
```

It should print `/usr/local/bin/lamp`

Now you can run the following from anywhere on your computer:

```
lamp
```

This should print a list of available commands in the CLI.

Now you can run `lamp` commands from anywhere on your computer, and it'll use your local version!

If this doesn't work, then you'll need to add `/usr/local/bin` to your PATH variable.

You should also install the following linting tools by following the linked instructions:

- <https://golangci-lint.run/welcome/install/>
- <https://github.com/daixiang0/gci?tab=readme-ov-file#installation>
- <https://github.com/bombsimon/wsl?tab=readme-ov-file#installation>

These will allow you to run `task lint` (to lint your code) and `task fix` (to fix linting errors automatically).

### Steps for setup on Windows Operating System

1. Download Taskfile by following the instructions at: <https://taskfile.dev/installation/>.

2. Run the following command from the root of the repo to build the CLI, this will create an executable file called `amp` in the bin folder.
   `task build`

3. Open command prompt as administrator. You can choose a directory such as C:\Windows or C:\Windows\System32 for system-wide availability, or you can create a new directory and add it to the "Path" variable.

4. Run the following commands.
   `echo @echo off > lamp.bat`
   `echo "C:\Users\YourUsername\Documents\cli\bin\amp.exe" %* >> lamp.bat`

   Replace "C:\Users\YourUsername\Documents\cli\bin\amp.exe" with the actual path to the `amp.exe` file. Make sure to keep the double quotes around the file path if it contains spaces.

5. You can now run the command `lamp` from anywhere in the command line, and it will execute the `amp.exe` file.

#### Ongoing Development

Whenever you make code changes, and want to test it locally, run

```
task build
```

#### Check version

To check which version `lamp` is pointing to (`dev` / `local`/ `staging` / `prod`), run

```
lamp version
```

Now you can run `lamp` commands from anywhere on your computer and it'll use your latest code!

## Releasing

Releases are built with [GoReleaser Pro](https://goreleaser.com/pro/) from `.goreleaser.yaml`. Run it on a Mac, because the macOS installer is built and signed with Apple's own tools. `GORELEASER_KEY` must hold the Pro license key.

```
git tag v1.2.3
git push origin v1.2.3
goreleaser release --clean
```

To try the build without publishing anything, run `goreleaser release --snapshot --clean` and look in `dist/`.

### The macOS installer

Every release includes `amp_macOS.pkg`, which works on both Intel and Apple silicon Macs. Double-clicking it installs `amp` into `/usr/local/bin`. The file name has no version in it, so this link always downloads the newest release:

<https://github.com/amp-labs/cli/releases/latest/download/amp_macOS.pkg>

macOS refuses to open an installer downloaded with a browser unless Apple has notarized it. Signing and notarization run only when these environment variables are set. Both certificates are read from your keychain:

| Variable | What it holds |
| --- | --- |
| `MACOS_APPLICATION_IDENTITY` | The name of the "Developer ID Application" certificate in your keychain, such as `Developer ID Application: Example, Inc. (ABCDE12345)`. Signs the `amp` binary. |
| `MACOS_INSTALLER_IDENTITY` | The name of the "Developer ID Installer" certificate in your keychain, such as `Developer ID Installer: Example, Inc. (ABCDE12345)`. Signs the installer. |
| `MACOS_NOTARY_PROFILE` | The name of a keychain profile made with `xcrun notarytool store-credentials`. Sends the installer to Apple. |

Set all three. With none of them set, the release still succeeds, but `amp_macOS.pkg` is unsigned. With the two certificate names set and no profile, it is signed but not notarized, and macOS still refuses it. Don't link to an unsigned installer from the docs or the dashboard.

After a signed release, check the installer before pointing anyone at it:

```
pkgutil --check-signature dist/pkg/amp-pkg_all/amp_macOS.pkg
spctl --assess --type install -vv dist/pkg/amp-pkg_all/amp_macOS.pkg
```

## Trouble shooting

If you encounter issues with `lamp login` try `lamp logout` and login again.
