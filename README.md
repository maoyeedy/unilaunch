# unilaunch

See your Unity projects and launch one from the terminal, without starting Unity Hub.

![Unity projects in a terminal, with details of the selected one](docs/assets/main-latte.png)

## Installation

It needs the [Unity CLI](https://docs.unity.com/en-us/unity-cli/use-unity-cli) (`unity`) on `PATH`.

Download the archive for your system from
[Releases](https://github.com/maoyeedy/unilaunch/releases/latest), unpack it and put `unilaunch` on
your `PATH`. Then run `unilaunch`.

`unilaunch Kart` launches the project named `Kart` (case-insensitive). Anything else -- like `unilaunch kart` when the name is different -- never launches on its own: in a terminal it opens a short list filtered by what you typed so you pick the project; in a script or pipe it prints the matching names and exits with an error.

To install editors and modules you still need Unity Hub or the Unity CLI.

## Development

Needs Go 1.27.4 or newer and `just`.

```shell
just check
just install   # puts unilaunch in ~/.local/bin
```