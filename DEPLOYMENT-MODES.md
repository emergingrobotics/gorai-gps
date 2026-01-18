# Deployment Modes

The Gorai GPS service supports two deployment modes with different architectures and use cases.

## Mode Comparison

| Aspect | Native Mode ✅ | Container Mode ⚠️ |
|--------|---------------|-------------------|
| **Status** | TESTED, recommended | NOT TESTED, future work |
| **Architecture** | Library imported into single binary | Standalone binaries in containers |
| **Deployment** | One process (e.g., gorai-lite) | Multiple processes/containers |
| **Memory** | ~10-12 MB | ~20-24 MB |
| **Startup** | <100ms | ~500ms |
| **Use Case** | gorai-lite, single-binary deployments | K3s, microservices (future) |
| **Build** | `make build-native` | `make build-container` |

---

## Native Mode (RECOMMENDED ✅)

### Architecture

```
┌─────────────────────────────────────┐
│         Single Binary               │
│       (e.g., gorai-lite)            │
│                                     │
│  ┌─────────────┐  ┌──────────────┐│
│  │ GPS         │  │ GPS          ││
│  │ Publisher   │  │ Logger       ││
│  │ (library)   │  │ (library)    ││
│  └──────┬──────┘  └──────┬───────┘│
│         │                │         │
│         └────────┬───────┘         │
│                  │                 │
│         ┌────────▼────────┐        │
│         │  NATS Client    │        │
│         └────────┬────────┘        │
└──────────────────┼──────────────────┘
                   │
                   ▼
            NATS Server
```

### How It Works

1. Import `pkg/gps/publisher` and `pkg/gps/logger` as Go libraries
2. Create publisher and logger instances with configuration
3. Run them in goroutines within your main process
4. Everything runs in one binary - no inter-process communication overhead

### Example: gorai-lite Integration

```go
package main

import (
    "context"
    "log"

    "github.com/gorai/gorai-gps/pkg/gps/publisher"
    "github.com/gorai/gorai-gps/pkg/gps/logger"
)

func main() {
    ctx := context.Background()

    // Start GPS publisher
    gpsPub, _ := publisher.New(&publisher.Config{
        NATSURL:   "nats://localhost:4222",
        Device:    "/dev/ttyUSB0",
        Namespace: "gorai",
        RobotName: "my-robot",
    })
    go gpsPub.Start(ctx)

    // Start GPS logger (optional - for debugging)
    gpsLog, _ := logger.New(&logger.Config{
        NATSURL:   "nats://localhost:4222",
        Namespace: "gorai",
        RobotName: "my-robot",
        Verbose:   true,
    })
    go gpsLog.Start(ctx)

    // ... rest of gorai-lite functionality
    // (camera, motors, navigation, etc.)

    select {}  // Keep running
}
```

### Benefits

✅ **Single binary** - One executable to deploy and manage
✅ **Lower memory** - No process overhead for multiple containers
✅ **Faster startup** - No container initialization
✅ **Easier debugging** - Everything in one process
✅ **Simpler deployment** - Copy one file and run
✅ **Better performance** - No inter-process communication

### Use When

- Building gorai-lite or similar monolithic applications
- Deploying to resource-constrained devices (Raspberry Pi)
- You want simplicity and minimal overhead
- Single-node deployments
- Development and testing

### Build

```bash
# Default mode
make build

# Explicit
make build-native

# Creates: bin/gps-native (example)
```

### Integration

```go
// In go.mod
require github.com/gorai/gorai-gps v0.1.0

// For local development
replace github.com/gorai/gorai-gps => ../gorai-gps

// In code
import "github.com/gorai/gorai-gps/pkg/gps/publisher"
```

---

## Container Mode (NOT YET TESTED ⚠️)

### Architecture

```
┌──────────────────┐  ┌──────────────────┐
│  GPS Publisher   │  │  GPS Logger      │
│   Container      │  │   Container      │
│                  │  │                  │
│  ┌────────────┐  │  │  ┌────────────┐ │
│  │ Standalone │  │  │  │ Standalone │ │
│  │  Binary    │  │  │  │  Binary    │ │
│  └──────┬─────┘  │  │  └──────┬─────┘ │
│         │        │  │         │       │
└─────────┼────────┘  └─────────┼───────┘
          │                     │
          └──────────┬──────────┘
                     │
                     ▼
              NATS Server
             (separate pod)
```

### How It Works

1. Build standalone binaries (`cmd/gps-publisher`, `cmd/gps-logger`)
2. Package into containers
3. Deploy via podman compose or K3s
4. Services communicate via NATS

### Example: podman-compose.yaml (Future)

```yaml
version: '3'
services:
  nats:
    image: nats:2.10-alpine
    ports:
      - "4222:4222"

  gps-publisher:
    image: localhost/gps-publisher:latest
    environment:
      - NATS_URL=nats://nats:4222
      - GPS_DEVICE=/dev/ttyUSB0
    devices:
      - /dev/ttyUSB0:/dev/ttyUSB0
    depends_on:
      - nats

  gps-logger:
    image: localhost/gps-logger:latest
    environment:
      - NATS_URL=nats://nats:4222
    depends_on:
      - nats
```

### Benefits (Future)

- **Service isolation** - Each service in its own container
- **Independent scaling** - Scale publisher/logger separately
- **Language flexibility** - Could rewrite in Python/Rust without affecting others
- **K8s native** - Fits Kubernetes deployment model

### Drawbacks

- **Higher overhead** - Multiple processes/containers
- **More complex** - More moving parts to manage
- **Slower startup** - Container initialization time
- **More memory** - Each process has its own overhead

### Use When (Future)

- Multi-node deployments in K8s
- Need service-level isolation
- Want independent scaling
- Microservices architecture preferred

### Build

```bash
make build-container

# Creates:
#   bin/gps-publisher  (⚠️ untested)
#   bin/gps-logger     (⚠️ untested)
```

### Current Status

⚠️ **NOT YET TESTED** - The binaries compile but:
- No Containerfiles created yet
- No K8s manifests tested
- No podman compose files
- No integration testing
- Not recommended for production

This mode will be implemented and tested in a future release.

---

## Which Mode Should I Use?

### Use Native Mode If...

✅ You're building gorai-lite or similar single-binary application
✅ You want simplicity and minimal overhead
✅ You're deploying to a single node (Raspberry Pi, etc.)
✅ You want the best performance
✅ You're doing development and testing

**→ This is the RECOMMENDED mode.**

### Use Container Mode If...

⚠️ You're planning to deploy to K8s with service isolation (future)
⚠️ You need independent scaling of GPS service (future)
⚠️ You want to use podman compose (future)

**→ This mode is NOT YET TESTED. Wait for future release.**

---

## Migration Path

### Current: Native Mode

```go
// gorai-lite/main.go
import "github.com/gorai/gorai-gps/pkg/gps/publisher"

pub, _ := publisher.New(&publisher.Config{...})
go pub.Start(ctx)
```

### Future: Container Mode

```yaml
# podman-compose.yaml or K8s manifest
apiVersion: apps/v1
kind: Deployment
metadata:
  name: gps-publisher
spec:
  template:
    spec:
      containers:
      - name: gps-publisher
        image: localhost/gps-publisher:latest
```

You can migrate from native to container mode later without changing the GPS service code itself.

---

## Recommendations

**For Now:**
- ✅ Use native mode exclusively
- ✅ Build gorai-lite with GPS library integrated
- ✅ Test with built-in simulator (`/dev/gps-sim`)
- ✅ Deploy as single binary to Raspberry Pi

**For Future:**
- ⏳ Wait for container mode testing
- ⏳ Wait for K8s manifest verification
- ⏳ Wait for podman compose examples
- ⏳ Wait for integration documentation

---

## FAQ

**Q: Can I use both modes?**
A: No need to choose - the code supports both. But only native mode is tested.

**Q: Will container mode be faster?**
A: No, native mode is faster (single process, no container overhead).

**Q: Why provide container mode if it's untested?**
A: To support future multi-node K8s deployments and service isolation. It's there when you need it.

**Q: Can I test container mode now?**
A: The binaries compile, but deployment hasn't been tested. Use at your own risk.

**Q: How do I switch modes?**
A: Native mode = import the library. Container mode = use the cmd/ binaries. They're independent.

**Q: What about gorai framework integration?**
A: Native mode integrates cleanly via Go imports. Container mode would use RDL and K8s manifests (future).
