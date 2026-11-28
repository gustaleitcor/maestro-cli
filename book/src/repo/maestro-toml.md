# maestro.toml: how the image is run

`maestro.toml` is an optional file at the root of the repository, beside the
Dockerfile. It says how many containers a run starts and with which
arguments, how much of a machine each one may use, and which files to keep.

Every key is optional. A key you leave out keeps the default from the
[previous chapter](dockerfile.md#what-a-dockerfile-alone-gets-you): one
container, the image's own command, 1 core, 512 MB, any machine, no files.
A line runs for as long as the server lets it, a week unless your
administrator set another limit.

This is the template's file, with its comments removed:

```toml
lines = [
  "-t 10 out.txt",
  "-t 20 --label 'long run' out.txt",
]

outputs = ["out.txt"]
```

Maestro reads `maestro.toml` when it builds the repository and keeps the
result with the build, so every run of a build has the same lines. To change
them, push the change and build again, or
[send the file with a run](local-files.md).

The sections below add one key at a time. Each can be tried on your copy of
the template: edit, push, and `maestro build <your copy> --watch`.

## `lines`

Each string is one line, and a run starts one container for each line. The
line's words replace the image's `CMD`, so the program receives them as its
arguments. The template's two lines start these two containers:

```text
python -u /app/main.py -t 10 out.txt
python -u /app/main.py -t 20 --label 'long run' out.txt
```

Maestro splits a line into words at spaces. Single quotes, double quotes and
backslashes keep words together the way they do in a shell, so `'long run'`
reaches the program as one argument. Nothing else is special, because no
shell runs the line. A `$HOME` or a `*` reaches the program as typed. A
program that needs a shell can be a shell script.

Add a third line, and the next build says `3 lines`:

```toml
lines = [
  "-t 10 out.txt",
  "-t 20 --label 'long run' out.txt",
  "-t 5 --label quick out.txt",
]
```

A run has at most 5000 lines. When a list gets long or follows a pattern, a
[generator](generator.md) can compute it.

`lines` was called `parameters` before. Maestro still reads a
`maestro.toml` that says `parameters`, and refuses one that has both.

## `outputs`

```toml
outputs = ["out.txt", "results/", "plots/summary.png"]
```

These are the files Maestro copies out of each container when it ends,
whether the program succeeded or failed. Each path is a path inside the
container. A relative one starts at the image's `WORKDIR`, which is `/work`
in the template. A directory is kept with everything in it.

A file the program didn't write is listed as missing, and the line's status
doesn't change because of it.

What the container prints is always kept, as `stdout.log` and `stderr.log`,
whatever `outputs` says. [What a line leaves behind](../use/results.md) shows
where everything ends up.

## `cpus` and `memory`

```toml
cpus   = 4      # whole cores; default 1
memory = 8192   # MB; default 512
```

These two numbers do two jobs.

They limit the container. It can use the processor time of `cpus` cores and
no more. If it takes more memory than `memory`, the kernel kills it, and the
line ends `failed`, usually with exit code 137.

They also decide where and when the line starts. A machine starts a line
only when that many cores and that much memory are free on it. A smaller
request fits on more machines and starts sooner. Maestro refuses a run when
one of its lines would not fit on any machine it may use, even an empty one:

```text
line 3 asks for 64 cpus and 512 MB, which no machine it may use has for lines even with nothing else on it (see `maestro machines list`)
```

`maestro machines` shows what each machine has. A program doesn't learn its
limit by counting the machine's cores, so read
[how many threads to start](container.md#how-many-threads-to-start) before
giving a multithreaded program more than one core.

## `timeout`

```toml
timeout = 120   # minutes; default: the server's limit, a week unless your administrator set another
```

This is the longest each line may run, in minutes. It must be at least 1,
and at most the server's limit. Maestro refuses a run whose lines ask for
more:

```text
line 1 asks for a timeout of 12000 minutes, longer than the 168 hours a line may run on this server; give timeout = 10080 or less in maestro.toml
```

When a line runs longer than its `timeout`, Maestro stops it, keeps its
logs and outputs, and ends it as `error` with the note "stopped after 2h,
the timeout this line asked for". The program finds its time in seconds in
[`MAESTRO_TIME`](container.md#what-maestro-tells-the-program), so it can
stop on its own a little before and write what it has. The template's
`knapsack` branch does this for its solver, as
[Fuller examples](examples.md#knapsack-a-solver-job) shows.

`timeout` was called `time` before, and was written as a duration such as
`"90m"`. Maestro still reads a `maestro.toml` that says `time`, and refuses
one that has both.

## `retries`

```toml
retries = 2   # default: 0
```

This is how many times a line goes back to the queue when it loses its
machine: the machine restarted, an administrator removed it, or its
container disappeared. The line then starts again from the beginning, on
whichever machine has room, and its details on the Maestro page say how
many attempts it took. Give a number from 0 to 5. With 0, such a line ends
as `error`.

A line that exits with a code, that you cancel, or that runs out of
[`timeout`](#timeout) never goes back to the queue.

## `env`

```toml
env = { SEED = "42", MODE = "fast" }
```

These variables are set in every container's environment. A name is made of
letters, digits and `_`, and can't start with a digit. It also can't start
with `MAESTRO_`, which is reserved for the
[variables Maestro sets itself](container.md#what-maestro-tells-the-program).

Don't put secrets in `env`. Maestro stores the environment with the run and
shows it on the line's page.

## `machines`

```toml
machines = ["Q1", "Q2"]
```

The lines run only on these machines. The names come from `maestro machines`,
and upper or lower case doesn't matter. A name that doesn't exist refuses
the run.

Leave `machines` out unless the program needs particular hardware. With no
`machines`, a line starts on whichever machine has room first.

## `network`

```toml
network = true
```

By default a container has no network at all, not even the machine's own
loopback. It reads what the image holds and writes its outputs, and it
can't reach the machine's services, the other machines, or the internet.
Set `network = true` for a program that downloads its data or packages
while it runs, or that talks to a service. Its containers then reach what
the machine's user reaches.

What the image needs is better put in it when it is built, since the build
always has the network. A run that downloads as it goes depends on what the
server gives that day, and its record can't say what that was.

Runs queued before Maestro had this key keep the network they had.

## `outputs_layout`

```toml
outputs_layout = "shared"   # default: "per-line"
```

With `per-line`, each line's outputs go in a directory of its own,
`<run>/<line>/<path>`. Two lines can both write `out.txt` and both files are
kept.

With `shared`, every line's outputs go into one tree for the whole run,
`<run>/shared/<path>`. This suits a program whose lines each fill in part of
one results directory, such as `results/<instance>/<seed>.json`. When two
lines write the same path, the one Maestro collects last overwrites the
other, so give each line paths of its own. Logs stay separate for each line
in both layouts.

## `outputs_mode`

```toml
outputs_mode = "continuous"   # default: "once", when the line ends
```

This says when Maestro copies a line's logs and outputs out of its
container. With `"once"`, the default, it copies them when the line ends.
With `"continuous"`, it also copies them while the line runs, as often as
your administrator set (`outputs copy seconds` in `maestro settings`, 30
minutes by default). Each copy takes the place of the one before, in the
same directory and within the same limit. If the line then loses its
machine, it keeps the last copy, and its note says when that copy was taken.
It suits a line that runs for days and writes results as it goes. A line
that ends within hours doesn't need it.

The copy holds what the program had written when Maestro took it, so a file
it was in the middle of writing can be cut short. A program that writes its
results to a new file and then renames it over the old one leaves a whole
file to copy.

`outputs_mode = "continuous"` was asked for before with `outputs_every`, a
duration of at least `"10m"` such as `"30m"`, which also set how often.
Maestro still reads a `maestro.toml` with `outputs_every`, at the interval
it gives, and refuses one that has both.

## `dockerfile`

```toml
dockerfile = "docker/Dockerfile"
```

Maestro builds the image from this file. The path starts at the root of the
repository and must stay inside it. The root remains the build's context, so
`COPY` paths in that Dockerfile still start at the root.

## `generator`

```toml
generator = "genvrs.py"
```

This names a Python script in the repository that computes lines. They come
after the lines of `lines`, and the script can give each of its lines
its own `cpus`, `memory`, `env`, `outputs`, `timeout` and `retries`. The
[next chapter](generator.md) is about it.

## When the file is wrong

An invalid `maestro.toml` fails the build, and the last lines of the build
log say why. A misspelt key is an error too, so that a typo isn't silently
ignored:

```text
maestro.toml: unknown key "paramters" (known: lines, machines, generator, dockerfile, outputs, outputs_layout, outputs_mode, network, cpus, memory, env, time, retries)
```

[maestro.toml keys](../reference/maestro-toml.md) lists every key with its
default and its limits on one page.
