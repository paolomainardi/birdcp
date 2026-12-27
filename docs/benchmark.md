# Speed

| Copied               | birdcp  | `scp`    | `rsync` |
| -------------------- | ------- | -------- | ------- |
| 1 file of 256 MiB    | `4.8 s` | `5.1 s`  | `5.0 s` |
| 1,000 files of 4 KiB | `1.5 s` | `92.0 s` | `0.8 s` |

`scp` waits for the other device several times for each file. birdcp sends up to 32 small files at a time, and `rsync` sends them all in one stream.

These are the medians of 3 runs between two Linux devices with a direct NetBird connection and 23 ms of latency, with birdcp 0.6.0, OpenSSH 10.6 and rsync 3.5.

To measure your own devices, run [`scripts/benchmark.sh`](../scripts/benchmark.sh) with the name of the device in birdcp and its SSH address:

```sh
scripts/benchmark.sh desktop me@desktop.netbird.cloud
```
