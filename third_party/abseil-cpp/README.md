# Abseil C++ in Cobalt Standalone

This directory contains the standalone GN build definitions for Abseil C++ (`abseil-cpp`), structured to match the build layout in the Fuchsia platform tree (`//third_party/abseil-cpp`).

## Directory Layout
* `src/`: Git submodule containing the upstream Abseil C++ source repository (`https://fuchsia.googlesource.com/third_party/abseil-cpp/`).
* `BUILD.gn`: Root GN build file defining global Abseil configs (e.g., `abseil_config`).
* `absl/`: Wrapper package subdirectories containing GN build files (`BUILD.gn`) that compile the C++ sources located under `src/absl/`.

---

## How to Uprev Abseil to Match Fuchsia

When updating (upreving) `abseil-cpp` in Cobalt standalone to match a new revision in the Fuchsia platform tree, follow these steps:

### 1. Update the Git Submodule
Check out the target Abseil revision in the `src/` submodule (matching the revision pinned in Fuchsia's platform manifests):
```bash
cd third_party/abseil-cpp/src
git fetch origin
git checkout <commit_hash_or_branch>
cd ../../..
```

### 2. Sync GN Build Files from Fuchsia
The GN build definitions (`BUILD.gn` and all `absl/.../BUILD.gn` files) in this directory must mirror the corresponding build files in Fuchsia's `//third_party/abseil-cpp/` directory.

When Abseil is upreved in Fuchsia, source file lists, target dependencies, or package subdirectories may change. To sync Cobalt standalone with Fuchsia:
1. Compare the `BUILD.gn` files in Cobalt standalone against Fuchsia's `third_party/abseil-cpp/`.
2. Copy any added, modified, or updated `BUILD.gn` files from Fuchsia's `third_party/abseil-cpp/` into this directory, maintaining the exact same directory structure.

If you have a local checkout of the Fuchsia tree alongside Cobalt standalone, you can sync the build files using simple `cp` commands:
```bash
# 1. Copy the root BUILD.gn file
cp /path/to/fuchsia/third_party/abseil-cpp/BUILD.gn third_party/abseil-cpp/

# 2. Copy all build package directories under absl/
cp -r /path/to/fuchsia/third_party/abseil-cpp/absl/* third_party/abseil-cpp/absl/
```

### 3. Verify Build
Run the standalone Cobalt build to confirm that all targets compile cleanly against the updated Abseil revision and build definitions:
```bash
python3 cobaltb.py build
```
