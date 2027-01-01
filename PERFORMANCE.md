# Measuring receive performance

The browser benchmark times the upload request from the browser’s request start through the final response. It excludes opening the page, user approval and verification. The receiver still authenticates the ticket, stages the file and publishes it before responding. The OS can buffer writes. This does not measure a disk flush or predict Wi-Fi speed.

## Results

Compared with `3a23407` on Linux amd64, Intel Core 5 210H, Go 1.27.5, Chromium 160 and a local Btrfs filesystem. Both builds used the release flags for their respective revisions.

| Measurement | Before | Optimized |
| --- | ---: | ---: |
| 256 MiB upload over loopback HTTPS | 573.0 ms | 302.3 ms |
| Upload throughput | 446.8 MiB/s | 846.8 MiB/s |
| Linux amd64 executable | 8,384,672 bytes | 7,737,504 bytes |

Each binary received the same random file nine times in alternating order. Every saved file passed SHA-256 verification. The medians show a 1.90× throughput gain. The receiver uses HTTP/1.1 over TLS 1.3 for its single active upload. Release builds also omit HTTP/2 from the updater, which still uses HTTPS.

The following medians isolate the save operation using an in-memory source, five runs per build. Allocations count the total Go heap bytes allocated per batch.

| Workload | Before | Optimized | Bytes allocated before | Bytes allocated after |
| --- | ---: | ---: | ---: | ---: |
| 1 KiB | 72.1 µs | 35.0 µs | 264,170 | 2,455 |
| 32 MiB | 4.99 ms | 5.07 ms | 264,058 | 263,642 |
| 100 × 4 KiB, distinct names | 2.69 ms | 2.57 ms | 398,145 | 101,939 |
| 100 × 4 KiB, same name | 8.71 ms | 2.64 ms | 2,384,699 | 104,861 |

The 32 MiB save times overlapped across runs. The large upload improvement came from the HTTP change. Smaller batches benefit from allocating only the buffer they need and skipping repeated filename collisions.

## Reproduce

Run from the repository root in a POSIX shell with Go and Python 3.11+ installed. Set `TMPDIR` to an existing directory on the filesystem to test. On Linux, the default may be a RAM disk. The browser test needs room for the source and a received copy.

```sh
work=$(mktemp -d)
mkdir "$work/base"
git archive 3a23407 | tar -x -C "$work/base"
cp internal/receive/benchmark_test.go "$work/base/internal/receive/"
(cd "$work/base" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$work/before" .)
CGO_ENABLED=0 go build -tags nethttpomithttp2 -trimpath -buildvcs=false -ldflags="-s -w" -o "$work/after" .

python3 -m venv "$work/venv"
. "$work/venv/bin/activate"
python -m pip install playwright==1.66.1
python -m playwright install --only-shell chromium
python scripts/benchmark.py --mib 256 --runs 9 "$work/before" "$work/after"

(cd "$work/base" && go test ./internal/receive -run '^$' -bench Save -benchtime=200ms -count=5)
go test ./internal/receive -run '^$' -bench Save -benchtime=200ms -count=5
```

Set `CHROMIUM_BIN` to use an existing Chromium executable. Use a quiet machine for comparisons. For a real network measurement, send a representative file from the other device and check the elapsed time printed by recv.
