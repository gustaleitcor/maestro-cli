# Choosing the policies

An administrator sets the scheduler up on the Maestro page, under Admin ›
Settings. [Policies and the score](../how/score.md) explains what each
policy and weight does.

A saved change applies from the scheduler's next pass, to lines that
haven't moved yet. Lines already assigned stay where they are.

## Starting from a preset

The Scheduler section has four buttons under "Start from". Each one fills
in the fields listed for it and leaves the others alone. Nothing is saved
until you press "Save changes", and Discard puts back what was saved last.

| Preset | What it sets | The queue it gives |
| --- | --- | --- |
| FIFO (baseline) | All three policies to `fifo`, all four weights to 0 | Lines go in the order they were queued. This is how a new Maestro starts. |
| DRF | `dispatcher = pq`, `share = drf`, ω4 = −1, the other weights 0 | The user who holds the least of the machines now goes next. |
| Fair-share | `dispatcher = pq`, `share = decay`, ω4 = −1, the other weights 0 | The user who used the least recently goes next. |
| Fair, with aging | `dispatcher = pq`, `share = drf`, ω3 = 1, ω4 = −1, the other weights 0 | As DRF, and a line gains on the others the longer it waits. |

## The sections of the page

### Scheduler

This section holds the policy of each of the three queues.

| Label | Setting | Can be |
| --- | --- | --- |
| User queue | `user` | `fifo`, `lcfs`, `siro`, `pq` |
| Dispatcher queue | `dispatcher` | `fifo`, `lcfs`, `siro`, `pq` |
| Machine queue | `machine` | Those four, and `fifo-skip`, `best-fit`, `weighted-best-fit`, `tetris` |

It also holds "Waiting on a machine" (`depth`, 3 by default) and the seed
that makes `siro` and the draw of a machine repeat.

### Fairness

This section holds the share measure, the four weights of the score, the
waiting horizon in minutes and the half-life in hours.

It also holds the user weights that `weighted-drf` divides by. Add a row
for each user who should count differently from the rest, with the user's
number and a weight for cores and for memory. Everyone without a row has 1
for both. `maestro queue` shows an administrator each user's number, as in
`Ada #7`.

### Limits

| Label | Setting | Default |
| --- | --- | --- |
| Images per user | `images_per_user` | 10, and at most 1000 |
| Cores per user | `user_max_cpus` | 0, which means no ceiling |
| Days a run is kept | `run_retention_days` | 0, which means until someone deletes it, and at most 3650 |

Lowering "Images per user" removes nobody's images at that moment. A user
who is over the new number loses images at their next build, which removes
as many of the ones they ran least recently as it takes to make room. The
build is refused only when runs are still using all the images that are
left.

"Cores per user" is a ceiling on the cores each user holds. A user's lines
assigned, starting and running count toward it, and their queued lines
don't. In a group's turn, a user's head isn't a candidate while its cores,
added to those, would be over the ceiling. The heads of other users go as
usual. Lowering it stops no line. It only holds back a user's next lines
until enough of theirs end. A line that asks for more cores than the
ceiling never starts, and while it is its user's head, their lines behind
it wait too. `maestro queue` tells a user when their next line waits for
the ceiling.

"Days a run is kept" has orq delete the logs and files of each run that
many days after its last line ended, keeping its record. A run with a line still waiting or running
doesn't expire, and neither does one its owner kept with
`maestro runs keep`. Lowering it deletes the runs it makes old within the
hour. [What orq keeps](retention.md#files-in-maestrodata) says how.

### The runner

How often orq looks at the machines, and how long it waits on them. Each
change applies from the runner's next tick.

| Setting | Default | Bounds | What it is |
| --- | --- | --- | --- |
| `tick_seconds` | 5 | 1 to 300 | How often the scheduler decides and the runner checks the running containers |
| `sweep_minutes` | 10 | 1 to 1440 | How often a machine with nothing to do is still checked for images it no longer needs |
| `machine_retry_seconds` | 30 | 5 to 3600 | How often a machine that can't be reached is tried again |
| `step_timeout_seconds` | 120 | 10 to 3600 | The longest one step on a machine may take: creating, starting or checking a container |
| `transfer_timeout_minutes` | 30 | 1 to 1440 | The longest copying an image to a machine, or a line's outputs from it, may take |
| `stop_timeout_seconds` | 10 | 0 to 600 | How long a stopped container gets to exit before it is killed |
| `expire_minutes` | 60 | 1 to 1440 | How often runs are looked through for those that expired |

A shorter tick starts lines sooner and has orq ask the machines more often.
`maestro export --steps` shows how long each tick's decision takes.

### The generator

What a generator may take, and what a run may ask for. Each change applies
to the next build or run.

| Setting | Default | Bounds | What it is |
| --- | --- | --- | --- |
| `generator_timeout_seconds` | 30 | 1 to 600 | The longest a generator may run |
| `generator_memory_mb` | 256 | 16 to 4096 | The most memory a generator may use |
| `lines_per_run` | 5000 | 1 to 100000 | The most lines a run may have, from `parameters` and the generator together |
| `retries_per_line` | 5 | 0 to 100 | The most `retries` a line may ask for |
| `max_file_kib` | 1024 | 1 to 16384 | The largest generator, or file sent with `-c`, `-g` or `-f`, that is read |

Changing the generator's memory has orq compile its Python again, which
takes a few seconds at the next script. A build whose generator is running
then finishes first.

### Lines

What a line gets when its `maestro.toml` and the generator don't say. A
build keeps what it read, so a change applies to builds made after it.

| Setting | Default | Bounds | What it is |
| --- | --- | --- | --- |
| `line_cpus` | 1 | 1 to 1024 | The cores a line gets when its `maestro.toml` doesn't say |
| `line_memory_mb` | 512 | 6 to 16777216 | The memory a line gets when its `maestro.toml` doesn't say |
| `run_max_hours` | 168 | 0 to 87600 | The longest a line may run, and the most its `time` may ask for. orq stops a line that runs longer, keeps its logs and outputs, and ends it as `error`. 0 means no limit. |
| `run_pids` | 512 | 0 to 4194304 | The most processes a line's container may have at once. 0 means no limit. |
| `run_output_max_mb` | 1024 | 1 to 4194304 | The most a line keeps of its logs and outputs together. orq drops the rest and leaves a note on the line. |

### Builds

| Setting | Default | Bounds | What it is |
| --- | --- | --- | --- |
| `build_timeout_minutes` | 30 | 1 to 1440 | The longest a build may take |
| `builds_at_once` | 2 | 0 to 100 | How many builds a user may have running at once. 0 means no limit. |

### Signing in

| Setting | Default | Bounds | What it is |
| --- | --- | --- | --- |
| `session_ttl_hours` | 12 | 1 to 8760 | How long a session on the Maestro page lasts after signing in |
| `key_ttl_days` | 90 | 0 to 3650 | How long a Maestro key works after it was issued. 0 means for ever. A change applies to the keys already out. |

### The server

| Setting | Default | Bounds | What it is |
| --- | --- | --- | --- |
| `db_backups_kept` | 7 | 0 to 3650 | How many daily copies of the database are kept, when `DB_BACKUP_DIR` is set. 0 keeps every one. |

The settings under Lines, Builds, Signing in and The server were variables
of orq's environment before. Each variable that is set gives its setting a
first value, and from then on the page decides. [Environment
variables](../reference/env.md#variables-that-give-a-setting-its-first-value)
lists them.

## Checking what is in force

`maestro settings` prints the saved settings for any user, and
`maestro queue` ends with a one-line summary of them.

Each line records the settings it was assigned under and the group its user
was in. An export that spans a change of settings therefore still says which
settings served which line.

Settings saved before orq had three queues had a `select` policy, which
chose among a group's users. orq reads it as the `dispatcher` policy, so a
`pq` there stays `pq`. Their `allocate` and `staged_capacity` no longer set
anything.

If orq can't read the saved settings after an upgrade, it falls back to
FIFO in every queue so that lines keep starting, and its log says why. Save
the settings again to fix it.

## What administrators changed

orq records every change an administrator makes to the settings, to the
groups and who is in them, and to the machines. It also records each time
an administrator revokes a user's Maestro keys. A record says who made the
change, when, what it was, and the values before and after it, as JSON.
Admin › History lists the records, newest first, 50 at a time. Show what
changed lists the fields that differ.

A record never holds a secret. A machine's record has its address, its
host key, its reserve and the names of its proxy variables, but not its SSH
key or the values of those variables. Revoked keys are named by their
prefixes.

Saving the settings without changing them records nothing. A refused change
records nothing, and saves none of what it asked for.

The export of lines doesn't include the records. When you measure a period
for the thesis, History shows when the settings changed, so you can cut the
period there. Each line also keeps the settings it was assigned under.

The records are in orq's database, and orq keeps them as long as the
database. `GET /api/admin/actions` returns them, and with `before` set to a
record's `id`, the 50 older than it.

## Trying policies before choosing

[Comparing policies offline](sim.md) runs the same scheduler over a recorded
or generated workload, so you can compare two setups without waiting for the
lab to live through them.
