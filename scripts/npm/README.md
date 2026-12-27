# Square Cloud CLI

`@squarecloud/cli` installs the official [Square Cloud](https://squarecloud.app/en) CLI: deploy Discord bots, websites and APIs, and control and monitor your applications, databases, files and workspaces from the terminal. For macOS, Linux and Windows.

## Installation

```bash
npm install -g @squarecloud/cli
```

It needs a current LTS release of Node.js. The install downloads the binary for your system from the [GitHub release](https://github.com/squarecloudofc/cli/releases) and checks it against the release's checksums.

## Usage

```bash
squarecloud auth login    # sign in through the browser
squarecloud init          # write a squarecloud.app for the current directory
squarecloud upload        # deploy the current directory as a new application
squarecloud commit -r     # send your changes and restart it
squarecloud app logs -f   # follow the logs
```

`squarecloud --help` lists every command. In CI, set `SQUARECLOUD_API_KEY` instead of logging in.

## Update

npm installed this copy, so npm updates it:

```bash
npm install -g @squarecloud/cli@latest
```

[Documentation](https://docs.squarecloud.app/en/cli-reference/quickstart) · [CI/CD guide](https://docs.squarecloud.app/en/cli-reference/ci-cd) · [Source code](https://github.com/squarecloudofc/cli)
