// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_PUBLIC_DIAGNOSTICS_INTERFACE_H_
#define COBALT_SRC_PUBLIC_DIAGNOSTICS_INTERFACE_H_

#include <map>

#include "src/lib/util/status.h"
#include "src/public/lib/report_spec.h"

namespace cobalt {

// Interface for receiving diagnostic information about the functioning of the Cobalt Core library.
class DiagnosticsInterface {
 public:
  DiagnosticsInterface() = default;
  virtual ~DiagnosticsInterface() = default;

  // Called when Cobalt finishes an attempt to send observations to the server.
  //
  // |status| is the result of the attempt.
  virtual void SentObservationResult(const cobalt::util::Status& status) = 0;

  // Called when the Cobalt local Observation Store is updated.
  //
  // |status| is the result of the attempt.
  virtual void ObservationStoreUpdated(
      const std::map<lib::ReportSpec, uint64_t>& num_obs_per_report, int64_t store_byte_count,
      int64_t max_store_bytes) = 0;

  // Logged for every call to Logger along with which method was called and the project
  // that called it.
  // TODO(fxbug.dev/49715): mark this as pure virtual once it is overridden in Fuchsia.
  virtual void LoggerCalled(int perProjectLoggerCallsMadeMetricDimensionLoggerMethod,
                            const std::string& project) {}

  // Used to track how much data is stored per-class on disk.
  // TODO(fxbug.dev/49715): mark this as pure virtual once it is overridden in Fuchsia.
  // TODO(fxbug.dev/85571): use named types when InternalMetrics::TrackDiskUsage is fixed.
  // NOLINTNEXTLINE(bugprone-easily-swappable-parameters)
  virtual void TrackDiskUsage(int storageClass, int64_t bytes, int64_t byte_limit) {}
};

}  // namespace cobalt

#endif  // COBALT_SRC_PUBLIC_DIAGNOSTICS_INTERFACE_H_
