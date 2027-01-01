# Measuring receive performance

The browser benchmark times the upload request from the browser’s request start through the final response. It excludes opening the page, user approval and verification. The receiver still authenticates the ticket, stages the file and publishes it before responding. The OS can buffer writes. This does not measure a disk flush or predict Wi-Fi speed.

## Results

Compared with `c1a2f0e` on Linux amd64, Intel Core 5 210H, Go 1.27.5, Chromium 160 and a local Btrfs filesystem. Both builds used the release flags for their respective revisions.

| Measurement | Before | Optimized |
| --- | ---: | ---: |
| 256 MiB upload over loopback HTTPS | 494.9 ms | 208.1 ms |
| Upload throughput | 517.3 MiB/s | 1,230.2 MiB/s |
| Linux amd64 executable | 8,372,384 bytes | 7,733,408 bytes |

Each binary received the same random file nine times in alternating order. Every saved file passed SHA-256 verification. The medians show a 2.38× throughput gain. The receiver uses HTTP/1.1 over TLS 1.3 for its single active upload. Release builds also omit HTTP/2 from the updater, which still uses HTTPS.

The following medians isolate the save operation using an in-memory source, five runs per build. Allocations count the total Go heap bytes allocated per batch.

| Workload | Before | Optimized | Bytes allocated before | Bytes allocated after |
| --- | ---: | ---: | ---: | ---: |
| 1 KiB | 55.8 µs | 26.7 µs | 264,169 | 2,454 |
| 32 MiB | 4.19 ms | 4.13 ms | 264,044 | 263,633 |
| 100 × 4 KiB, distinct names | 2.15 ms | 2.06 ms | 398,566 | 101,961 |
| 100 × 4 KiB, same name | 6.92 ms | 2.10 ms | 2,386,284 | 103,272 |

The 32 MiB save times overlapped across runs. The large upload improvement came from the HTTP change. Smaller batches benefit from allocating only the buffer they need and skipping repeated filename collisions.

## Reproduce

Run from the repository root in a POSIX shell with Go and Python 3.11+ installed. Set `TMPDIR` to an existing directory on the filesystem to test. On Linux, the default may be a RAM disk. The browser test needs room for the source and a received copy.

```sh
work=$(mktemp -d)
mkdir "$work/base"
git archive c1a2f0e | tar -x -C "$work/base"
cp benchmark_test.go "$work/base/"
(cd "$work/base" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$work/before" .)
CGO_ENABLED=0 go build -tags nethttpomithttp2 -trimpath -buildvcs=false -ldflags="-s -w" -o "$work/after" .

python3 -m venv "$work/venv"
. "$work/venv/bin/activate"
python -m pip install playwright==1.66.1
python -m playwright install --only-shell chromium
python scripts/benchmark.py --mib 256 --runs 9 "$work/before" "$work/after"

(cd "$work/base" && go test . -run '^$' -bench Save -benchtime=200ms -count=5)
go test . -run '^$' -bench Save -benchtime=200ms -count=5
```

Set `CHROMIUM_BIN` to use an existing Chromium executable. Use a quiet machine for comparisons. For a real network measurement, send a representative file from the other device and check the elapsed time printed by recv.
