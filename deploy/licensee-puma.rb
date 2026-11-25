# Puma config for the licensee detection sidecar.
#
# licensee detection is CPU-bound and MRI Ruby has a GIL, so throughput scales
# with *processes*, not threads. WEB_CONCURRENCY worker processes each run the
# full detector; `preload_app!` loads licensee once before forking to keep
# memory down.
workers Integer(ENV.fetch("WEB_CONCURRENCY", "4"))
threads 1, 2
preload_app!
bind "tcp://0.0.0.0:3000"
