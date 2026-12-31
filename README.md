# unilaunch

See your Unity projects and launch one from the terminal, without starting Unity Hub.

![unilaunch](docs/assets/main-latte.png)

It lists the projects in Unity Hub. Press `enter` to launch one, or to switch to it when it is open
already. Press `m` to see everything else you can do with it. The mouse works too.

To skip the list, name the project. Part of the name is enough. When several projects match, it
asks which one, right below the prompt:

```sh
unilaunch kart
```

It does not replace Unity Hub: install editors and modules there, or with the Unity CLI.

## Install

unilaunch needs the [Unity CLI](https://docs.unity.com/en-us/unity-cli/use-unity-cli)
(`unity`) on `PATH`.

### Download

1. Download the archive for your OS and CPU from
   [Releases](https://github.com/maoyeedy/unilaunch/releases), for example
   `unilaunch_0.1.0_windows_amd64.zip` or `unilaunch_0.1.0_linux_arm64.tar.gz`.
2. Unpack it and put `unilaunch` (`unilaunch.exe` on Windows) on your `PATH`, for example in
   `~/.local/bin`.
3. Check it runs: `unilaunch --version`.

### Build from source

You need Go 1.27.4 or newer and `just`:

```sh
just install
```

This puts `unilaunch` in `~/.local/bin`.

## In scripts

```sh
unilaunch --no-tui   # plain list
unilaunch --json     # JSON
```

## More pictures

It takes its colors from your terminal, light or dark. `NO_COLOR` is respected.

![Dark terminal](docs/assets/main-mocha.png)
![Choosing between projects by name](docs/assets/pick-latte.png)
![Actions for a project](docs/assets/menu-latte.png)
![Narrow window](docs/assets/narrow-latte.png)

## License

MIT. See `LICENSE`.
