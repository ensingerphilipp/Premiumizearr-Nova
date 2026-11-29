# Premiumizearr-Nova
## Build 1.6.0

[![Build](https://github.com/ensingerphilipp/premiumizearr-nova/actions/workflows/build.yml/badge.svg)](https://github.com/ensingerphilipp/premiumizearr-nova/actions/workflows/build.yml)

*BUGFIX Release:*
* Fix errored-transfer reporting: failed uploads now mark the newest matched *arr history record (Sonarr no longer stuck in "downloading")
* Fix history pagination so failed uploads beyond the first 1,000 history records are found and reported
* Fix startup blocking on CIFS/SMB/NFS mounts - web UI is available before ownership changes and download cleanup finish
* Fix Config tab crash when the config has no Arrs section
* Fix blank web UI when served under a non-empty WebRoot path
* Fix numeric config fields being silently saved as 0 when cleared in the UI
* Fix web UI download speed readout stuck at 0 B/s and silently swallowed config-load errors

*NEW: Per-Arr subfolders - each configured *arr gets its own blackhole/downloads subfolder, locally and on Premiumize (opt-in)* ✅

*NEW: Opt-in blackhole directory polling for filesystems without reliable file watching* ✅

*NEW: Active Premiumize transfer cap (MaxActivePremiumizeTransfers, default 20)* ✅

*MAINTENANCE: Verification gate extended to 12 checks, Windows build support removed (Linux-only releases)*

## Enjoying so far? Im running on ☕
<a href="https://ko-fi.com/K3K819CODS"><img src="https://uploads-ssl.webflow.com/5c14e387dab576fe667689cf/5cbed8a4ae2b88347c06c923_BuyMeACoffee_blue-p-500.png" width="250px"></a>

## Overview 📝
Continuation and Improvement of the Premiumizearr Arr* Bridge Download Client compatible with Sonarr and Radarr.

This project is based on code from [Jackdallas' Premiumizearr](https://github.com/jackdallas/premiumizearr). 
It aims to improve its function and fix bugs as the Original Repo has gone stale and does not respond to issues and pull requests.
The code has been reused with modifications to suit my own use case.

* Complete Downloader Revamp (Fix EOF DataStream Error, Improve Speed, Graceful Resumable Downloads, Limitable Downloadspeed)
* Added .torrent support, Add Support for Single Files, Switch from ZIP API to Direct Download
* Fix Gui Row Ordering Bugs, Improve API
* Updated base images and dependencies
* Added Lidarr Support @FuJa0815
* Added Transfer-Only-Mode
* Several minor improvements and fixes

Next Steps:
* Fix Sonarr Connection Bugs

## Features

- Monitor blackhole directory to push `.magnet`, `.torrent`  and `.nzb` to Premiumize.me
- Monitor and download Premiumize.me transfers (web ui on default port 8182)
- Mark transfers as failed in Radarr & Sonarr

New blackhole submissions pause automatically when the Premiumize fair-use quota is exhausted and no booster points are available. Existing cloud transfers are not affected. Source files remain in the blackhole directory and are processed automatically after quota replenishment or booster activation.

Blackhole submissions are capped at 20 active Premiumize transfers by default. The cap counts every active transfer on the account, including downloads added manually, so it is a shared pool: keep the cap below your Premiumize limit if you want headroom for manual transfers. Set `MaxActivePremiumizeTransfers` in the configuration to choose a different cap.

## Install

### Docker
It is highly recommended to use the amd64 and arm64 docker images.

1. First create data, blackhole, downloads folders that will be mounted into the docker container.
2. Make sure all Folders and are writeable and readable by UID 1000 and GID 1000 (Or the UID GID you want to set and use -> see env variables in Docker Run)
3. Create or choose a network for the docker container to run in - **Important, if you have connection problems try explicitly disabling ipv6 for your docker network or docker daemon as ipv6 might break some things - see https://github.com/ensingerphilipp/Premiumizearr-Nova/issues/12**
5. Adapt the command below with the correct folders and network to run
6. Do not use sudo!


[Docker images are listed here](https://github.com/ensingerphilipp/premiumizearr-nova/pkgs/container/premiumizearr-nova)

```cmd
docker run -d --name premiumizearr \
  --network=compose_default \
  -v /mount/premiumize/data:/data \
  -v /mount/premiumize/blackhole:/blackhole \
  -v /mount/premiumize/downloads:/downloads \
  -e PGID=1000 \
  -e PUID=1000 \
  -p 8182:8182 \
  --restart unless-stopped \
  ghcr.io/ensingerphilipp/premiumizearr-nova:latest
```

If you wish to increase logging (which you'll be asked to do if you submit an issue) you can add `-e PREMIUMIZEARR_LOG_LEVEL=trace` to the command

For CIFS/SMB, NFS, or FUSE mounts, set permissions or UID/GID mapping on the host
so the container's `PUID`/`PGID` can read and write the mounted folders. Container
startup skips ownership changes on detected network mounts. When a network mount
is nested inside a local directory, startup still sets ownership of the local
directory and its local contents while excluding the network subtree. Ownership
work has a 10-second timeout for each target directory (including path resolution,
mount checks, and any selective traversal), followed by a 2-second forced-stop
deadline; a failure is logged and startup continues. To manage all ownership on
the host, add `-e PREMIUMIZEARR_SKIP_CHOWN=true` to skip these changes entirely.

The four-day download cleanup runs after the HTTP listener starts and before
the transfer loop begins downloading. A stalled downloads mount can still pause
that worker until the filesystem recovers, while the web UI remains available.
Keep `/data` (configuration and logs) and the application files on responsive
storage, since they are needed to start the daemon.

> Note: The /data mount is where the `config.yaml` and log files are kept
> You might need to run the docker command with UID GID 1000 on the host as well
> If you absolutely can not use docker, scroll to the bottom of the README for unsupported Installation-Methods, they are automatically built and untested.

## First Setup

### Premiumizearrd

Running for the first time the server will start on `http://0.0.0.0:8182`

If you already use this binding for something else you can edit them in the `config.yaml`

> WARNING: This app exposes api keys in the ui and does not have authentication, it is strongly recommended you put it behind a reverse proxy with auth and set the host to `127.0.0.1` to hide the app from the web.

### Sonarr/Radarr

- Go to your Arr's `Download Client` settings page
- Add a new Torrent Blackhole client, set the `Torrent Folder` to the previously set `BlackholeDirectory` location, set the `Watch Folder` to the previously set `DownloadsDirectory` location
- Add a new Usenet Blackhole client, set the `Nzb Folder` to the previously set `BlackholeDirectory` location, set the `Watch Folder` to the previously set `DownloadsDirectory` location
- Also: Dont forget to press the "Save" Button when editing settings inside premiumizearr-nova web-ui

### Reverse Proxy

Premiumizearr does not have authentication built in so it's strongly recommended you use a reverse proxy

#### Nginx

```nginx
location /premiumizearr/ {
    proxy_pass http://127.0.0.1:8182/;
    proxy_set_header Host $proxy_host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_redirect off;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $http_connection;
}
```

## License

This project is licensed under the **GNU General Public License v3.0** - see the [LICENSE](./LICENSE) file for details.

### Original Code

This project reuses code from [Jackdallas' Premiumizearr](https://github.com/jackdallas/premiumizearr), which is licensed under the **GNU General Public License v3.0**.

### Modifications

The following changes have been made to the original code:
- See Commit History
  
All modifications to the original code are also licensed under the same license, i.e., **GNU GPL v3**.

## Unsupported Installation Methods

Those methods should work but are discouraged and receive no support, you should use docker!

[Grab the latest release artifact links here](https://github.com/ensingerphilipp/premiumizearr-nova/releases/)

### Binary

#### System Install

```cli
wget https://github.com/ensingerphilipp/premiumizearr-nova/releases/download/x.x.x/Premiumizearr_x.x.x_linux_amd64.tar.gz
tar xf Premiumizearr_x.x.x.x_linux_amd64.tar.gz
cd Premiumizearr_x.x.x.x_linux_amd64
sudo mkdir /opt/premiumizearrd/
sudo cp -r premiumizearrd static/ /opt/premiumizearrd/
sudo cp premiumizearrd.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable premiumizearrd.service
sudo systemctl start premiumizearrd.service
```

#### User Install

```cli
wget https://github.com/ensingerphilipp/premiumizearr-nova/releases/download/x.x.x/Premiumizearr_x.x.x_linux_amd64.tar.gz
tar xf Premiumizearr_x.x.x.x_linux_amd64.tar.gz
cd Premiumizearr_x.x.x.x_linux_amd64
mkdir -p ~/.local/bin/
cp -r premiumizearrd static/ ~/.local/bin/
echo -e "export PATH=~/.local/bin/:$PATH" >> ~/.bashrc 
source ~/.bashrc
```

You're now able to run the daemon from anywhere just by typing `premiumizearrd`

### deb file

```cmd
wget https://github.com/ensingerphilipp/premiumizearr-nova/releases/download/x.x.x/premiumizearr_x.x.x._linux_amd64.deb
sudo dpkg -i premiumizearr_x.x.x.x_linux_amd64.deb
```

### Windows

There is no Windows build. Premiumizearr-Nova is released for Linux only (binary, deb, Docker); on Windows use the Docker image.
