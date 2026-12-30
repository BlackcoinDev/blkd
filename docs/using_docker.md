# Using Docker

- [Using Docker](#using-docker)
  - [Introduction](#introduction)
  - [Docker volumes](#docker-volumes)
  - [Known error messages when starting the blkd container](#known-error-messages-when-starting-the-blkd-container)
  - [Examples](#examples)
    - [Preamble](#preamble)
    - [Full node without RPC port](#full-node-without-rpc-port)
    - [Full node with RPC port](#full-node-with-rpc-port)
    - [Full node with RPC port running on TESTNET](#full-node-with-rpc-port-running-on-testnet)

## Introduction

With Docker you can easily build and run *blkd* as a Blackcoin full node. The Docker source file is located at [Dockerfile](../Dockerfile).

This documentation focuses on running a Docker container with *docker-compose.yml* files. For more information about Docker and Docker Compose, visit the official [Docker documentation](https://docs.docker.com/).

## Docker volumes

**Special diskspace hint**: The following examples use a Docker managed volume named *blkd-data*, which stores the full Blackcoin blockchain. Please make yourself familiar with [Docker volumes](https://docs.docker.com/storage/volumes/).

The *blkd-data* volume is reused when upgrading your *docker-compose.yml* file. Keep in mind that it is not automatically removed by Docker if you delete the blkd container. If you don't need the volume anymore, delete it manually with:

```bash
docker volume ls
docker volume rm blkd-data
```

## Known error messages when starting the blkd container

We pass all needed arguments to *blkd* as command line parameters in our *docker-compose.yml* file. Without a *blkd.conf* file or *sample-blkd.conf* next to the binary, *blkd* logs the following messages on startup, which can be ignored:

```bash
Error creating a default config file: open /sample-blkd.conf: no such file or directory
...
[WRN] BLKD: open /root/.blkd/blkd.conf: no such file or directory
```

## Examples

### Preamble

All following examples use these defaults:

- container_name: blkd
  Name of the docker container shown by `docker ps -a`.

- hostname: blkd **(very important to set a fixed name before first start)**
  The RPC server uses a TLS certificate bound to the hostname. Setting a fixed hostname ensures the certificate stays valid across container recreations.

- restart: unless-stopped
  Starts the *blkd* container when Docker starts unless manually stopped.

Create a directory with a *docker-compose.yml* file and run:

```bash
mkdir ~/blkd-docker
cd ~/blkd-docker
docker compose up -d
```

### Full node without RPC port

This example launches *blkd* and exposes only the default mainnet P2P port `15714`:

```yaml
services:
  blkd:
    container_name: blkd
    hostname: blkd
    build: https://github.com/BlackcoinDev/blkd.git#blackcoin
    restart: unless-stopped
    volumes:
      - blkd-data:/root/.blkd
    ports:
      - 15714:15714

volumes:
  blkd-data:
```

### Full node with RPC port

To use the RPC port of *blkd*, specify a username and strong password and expose port `15715` (RPC):

```yaml
services:
  blkd:
    container_name: blkd
    hostname: blkd
    build: https://github.com/BlackcoinDev/blkd.git#blackcoin
    restart: unless-stopped
    volumes:
      - blkd-data:/root/.blkd
    ports:
      - 15714:15714
      - 15715:15715
    command: [
        "--rpcuser=[CHOOSE_A_USERNAME]",
        "--rpcpass=[CREATE_A_VERY_HARD_PASSWORD]"
    ]

volumes:
  blkd-data:
```

### Full node with RPC port running on TESTNET

To run a node on testnet, pass `--testnet`. The ports for testnet are `25714` (P2P) and `25715` (RPC):

```yaml
services:
  blkd:
    container_name: blkd
    hostname: blkd
    build: https://github.com/BlackcoinDev/blkd.git#blackcoin
    restart: unless-stopped
    volumes:
      - blkd-data:/root/.blkd
    ports:
      - 25714:25714
      - 25715:25715
    command: [
        "--testnet",
        "--rpcuser=[CHOOSE_A_USERNAME]",
        "--rpcpass=[CREATE_A_VERY_HARD_PASSWORD]"
    ]

volumes:
  blkd-data:
```
