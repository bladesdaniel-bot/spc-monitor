# SPC Monitor

**Demo video:** [Watch the full plant demo](Spc%20Monitor%20video/EV-Battery-Plant-Full-Demo.mp4)

A real-time **statistical process control** service written in Go. It takes in measurements from production stations, learns what "normal" looks like for each one, and flags process drift **before** it turns into defective parts.

It's built to pair with the [EV Battery Plant Simulator](https://github.com/bladesdaniel-bot/ev-battery-plant-simulator). Together they form a closed loop: a hidden process problem starts, the monitor detects it, and an automated maintenance crew is dispatched to fix the root cause, with no human in the loop.

It also serves the plant's control screens, all fed live by the simulator: a production dashboard, a supervisor's **Line HMI** with live station I/O, and **associate station screens** for the people running each station. Commands from those screens (Start all, E-stop, setpoints, andon calls) go back to the simulator through the monitor.

<!-- Demo GIF goes here -->

## Why SPC

Pass/fail inspection only reports a problem once parts are already out of spec. SPC watches the *pattern* of measurements, so it catches a process that is drifting while every part is still good. In the simulator demo, SPC flags laser weld optics contamination well before the plant's own defect alarm fires.

## Features

- **I-MR control charts** with limits locked to a baseline, so a drifting process can't drag its own limits along with it
- **Western Electric rules**: a point beyond 3σ, 2 of 3 beyond 2σ, 4 of 5 beyond 1σ, and 8 in a row on one side of center
- **Moving range chart** to catch a process that becomes erratic even when its average hasn't moved
- **Process capability**: Cp, Cpk, Pp and Ppk against engineering spec limits, color coded to automotive benchmarks
- **Live dashboard** served by the Go binary itself, with no external dependencies
- **Test data generator** that simulates stable, drifting, shifted and spiking processes
- **CORS support**, so browser-based systems like the plant simulator can stream readings directly
- **Production dashboard**: a tachometer for vehicles per hour against target with a shipped odometer, plant KPIs, a card for each line, an alert list, and every chart on one screen, grouped by line. Values are large enough to read on a wall display, and **Wall display** mode (or `?tv` in the address) goes full screen with no buttons
- **AI vision tile**: the vision gate's latest photo and heatmap, its verdict and score, and running PASS, REVIEW and REJECT totals
- **Line HMI** (`/hmi`): the supervisor's overview of both lines, with live station I/O (see below)
- **Associate station screens** (`/operator`): a live touch panel for each station (see below)
- **E-stop banner**: when an E-stop is hit, every screen shows which button was hit and whether it has been released yet
- **Windows build**: `spc-monitor.exe` runs on its own and opens the dashboard. If the monitor is already running, double-clicking it again just opens the dashboard

## Line HMI

`http://localhost:8090/hmi` is the supervisor's screen, styled like a high-performance (ISA-101) HMI: grey when normal, color only for something that needs attention.

- **Push buttons**: Start all, Controlled stop, Reset and a red E-STOP. Each one is only active when it can be used.
- **Both lines as a mimic**: every station with a stack light (green running, amber starved, blocked or planned stop, red fault, blue andon), its average cycle time and progress, and three I/O lights (part present, clamp extended, gate up). Parts wait on the conveyors in front of each station, supply stations sit above the stations they feed with their line-side stock, and robots, sensors and the vision camera show their live state and latest reading.
- **Alarm bar**: E-stops, faults with the reason (for example "clamp did not reach extended in 2.0 s"), broken light curtains, out-of-spec readings, quality holds and andon calls, worst first. Click one to open that station.
- **Tanks and line-side stock**: the Line 1 to Line 2 module buffer, the coolant tote with HI and LO marks, and stock bars for each station's components.
- **Setpoints**: the plant target in vehicles per hour, and the setpoint of any measured station, within its spec limits.
- **Trends**: the last 40 readings of every measured station against its spec band and setpoint.
- **PLC tags**: a filterable tag table with plant, line and station tags and every station's I/O points, with their addresses.
- **Station faceplates**: click a station for its details, a live side view of the machine (part present eye, stop gate, clamp, tool or robot, conveyor zone drive, and on robot cells the light curtain and door interlock), its five-step sequence with the current step and time limits, and its I/O table with inputs on `I:` and outputs on `O:`. Buttons: Clear fault, the station's service action, Reset cell guard, Change setpoint, Station screen and E-stop here.

The HMI can release and reset only its own E-stop. An E-stop hit at a station is released and reset at that station's screen, and the HMI shows which station is holding the stop.

## Associate station screens

`http://localhost:8090/operator` is the touch panel at a station. Pick the station from the menu, or open one directly, for example `/operator?station=L1-sides`.

- Work instructions that step along with the cycle, a cycle timer against takt, the latest readings with OK or OUT, and output for the last 60 minutes against target
- Andon buttons (maintenance, quality, material, team lead) and **Report a defect**, which puts the module on quality hold and calls Quality
- A message bar for what is happening on the line, such as a fault, a controlled stop or an E-stop
- **E-stop reset**: when this station's E-stop was hit, the screen walks through it: release the button, then press the blue Reset. On a robot cell whose light curtain was broken, **Reset cell guard**

## Architecture

```mermaid
flowchart LR
    SIM[Plant simulator<br/>TypeScript] -- readings + specs --> API
    SIM -- production + station snapshots --> API
    SIM -- each module's photo --> VIS[Vision inspector<br/>Python, PatchCore]
    VIS -- verdict + heatmap --> SIM
    SIM -- vision results --> API
    GEN[Data generator<br/>Go CLI] -- readings --> API
    subgraph Monitor[SPC Monitor - Go]
        API[HTTP API] --> STORE[(In-memory store)]
        API --> ENGINE[SPC engine<br/>limits, rules, capability]
        ENGINE --> STORE
        API --> QUEUE[(Command queue)]
    end
    API --> DASH[Live dashboard]
    API --> HMI[Line HMI]
    API --> OPS[Station screens]
    HMI -- commands --> QUEUE
    OPS -- commands --> QUEUE
    QUEUE -- commands --> SIM
    API -- alerts --> CREW[Auto crew<br/>in simulator]
```

## Quick start

Requires Go 1.22 or newer.

```bash
git clone https://github.com/bladesdaniel-bot/spc-monitor.git
cd spc-monitor
go run ./cmd/spc-monitor
```

On Windows you can double-click `spc-monitor.exe` instead. It opens the dashboard in your browser once it is ready (`-no-browser` turns that off).

Open http://localhost:8090 for the dashboard. In a second terminal, send a drifting process and watch the monitor catch it:

```bash
go run ./cmd/generator -mode drift
```

Generator modes are `stable`, `drift`, `shift` and `spike`. Run `go run ./cmd/generator -h` for all options.

**With the plant simulator.** Start the monitor, then open the simulator's `dist/Dashboard.html`. The dashboard, Line HMI and station screens come alive within a second or two. For the vision tile, start the simulator's vision inspector first. With both repos side by side in one folder, the simulator's `tools/Start Plant.bat` starts the inspector, the monitor and the simulator in order with one click.

## API

| Method | Endpoint | Description |
|---|---|---|
| GET | `/` | Live dashboard |
| GET | `/health` | Service health check |
| GET | `/series` | Every station and characteristic with its reading count |
| DELETE | `/series` | Clear all readings (the dashboard's **Clear data** button) |
| POST | `/measurements` | Add a reading: `station`, `characteristic`, `value`, optional `timestamp` |
| GET | `/measurements?station=&characteristic=` | All readings for one series |
| GET | `/limits?station=&characteristic=` | Control limits from the baseline |
| GET | `/violations?station=&characteristic=` | Limits, rule violations, MR violations, and capability if specs are set |
| PUT | `/specs` | Set spec limits: `station`, `characteristic`, `lsl`, `usl` |
| POST | `/production` | Plant snapshot from the simulator: lines, targets, mode, E-stop location and latch state, vision totals, holds |
| GET | `/production` | Latest plant snapshot, with `live` false once the simulator has been quiet for 10 seconds |
| POST | `/vision` | One inspection from the vision gate: station, part, verdict, score, photo and heatmap |
| GET | `/vision` | Latest inspection (without the pictures) |
| GET | `/vision/photo.png`, `/vision/heatmap.png` | Latest photo and heatmap |
| POST | `/stations` | Station snapshot from the simulator: every station's state, readings, I/O and sequence, andons, holds and messages |
| GET | `/stations` | Latest station snapshot, for the Line HMI and station screens |
| POST | `/commands` | Queue a command for the simulator (see below) |
| GET | `/commands` | The simulator collects and clears the waiting commands |
| GET | `/hmi` | Line HMI |
| GET | `/operator` | Associate station screens |

`/limits` and `/violations` accept an optional `baseline=N` (default 20).

**Commands.** Each command is JSON with a `type`:

| Type | Fields | From |
|---|---|---|
| `andon` | `station`, `kind` (maintenance, quality, material or teamlead) | Station screens |
| `cancel` | `station`, `kind` | Station screens |
| `defect` | `station` | Station screens |
| `estop` | `station`, `action` (release or reset) | Station screens |
| `plant` | `action`: start, stop, estop, release, reset, target, clear, service, setpoint or guardreset; `station` for clear, service, setpoint and guardreset; `value` for target (15 to 40) and setpoint | Line HMI |

The monitor checks each command and queues up to 200 for the simulator.

## How it works

**Control limits.** The first 20 readings of each series form the baseline. Sigma is estimated from the average moving range (MR-bar / 1.128), and the limits are set at the center line ± 3σ. These limits are then locked, and every later reading is judged against them.

**Rules.** Each reading is converted into sigmas from center and checked against the four Western Electric rules. Rules 3 and 4 catch small, sustained drifts that never cross a control limit.

**Capability.** Over the most recent 50 readings, Cp and Cpk use short-term sigma from moving ranges, while Pp and Ppk use the overall standard deviation. A gap between Cp and Cpk means the process is off center. A gap between Cpk and Ppk means it is moving over time.

**Chart colors.** A chart turns red only for a hard signal in its last 8 readings: a point beyond 3σ (rule 1), 8 in a row on one side (rule 4), or a reading out of spec. Rules 2 and 3 and moving range signals turn it amber, so ordinary noise doesn't make the wall display look like everything is on fire.

**Live screens.** The simulator posts a production snapshot and a station snapshot about once a second. The monitor keeps only the newest of each, and the dashboard, Line HMI and station screens poll them. Commands from the screens wait in a queue until the simulator collects them, so the screens never talk to the simulator directly.

## Project structure

```
cmd/spc-monitor/     HTTP server and embedded dashboard
  main.go            routes, startup, opens the dashboard
  production.go      plant snapshot feed (/production)
  vision.go          vision gate feed and pictures (/vision)
  operator.go        station snapshot feed, command queue, Line HMI and station screen pages
  web/Dashboard.html production and SPC dashboard
  web/HMI.html       Line HMI
  web/Operator.html  associate station screens
cmd/generator/       Test data generator
internal/spc/        Control limits, rules, and capability math
internal/store/      Thread-safe in-memory measurement store
spc-monitor.exe      Windows build
```

## Roadmap

- CUSUM and EWMA charts for faster detection of small drifts
- Alert acknowledgement with recorded cause and corrective action
- Server-Sent Events for instant alert delivery
- Persistent storage
- Unit tests and CI
