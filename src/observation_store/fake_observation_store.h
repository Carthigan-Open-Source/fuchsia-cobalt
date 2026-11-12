// Copyright 2026 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_OBSERVATION_STORE_FAKE_OBSERVATION_STORE_H_
#define COBALT_SRC_OBSERVATION_STORE_FAKE_OBSERVATION_STORE_H_

#include <cstddef>
#include <memory>
#include <utility>
#include <vector>

#include "src/observation_store/observation_store.h"
#include "src/public/lib/status.h"

namespace cobalt::observation_store::testing {

// A fake ObservationStoreWriterInterface.
class FakeObservationStore : public ObservationStoreWriterInterface {
 public:
  using ObservationStoreWriterInterface::StoreObservation;

  Status StoreObservation(std::unique_ptr<StoredObservation> message,
                          std::unique_ptr<ObservationMetadata> metadata) override {
    if (fail_calls_) {
      return Status(StatusCode::FAILED_PRECONDITION, "fail_calls was set");
    }
    messages_received.push_back(std::move(message));
    metadata_received.push_back(std::move(metadata));
    num_observations_added_++;
    return Status::OkStatus();
  }

  std::vector<std::unique_ptr<StoredObservation>> messages_received;    // NOLINT
  std::vector<std::unique_ptr<ObservationMetadata>> metadata_received;  // NOLINT

  [[nodiscard]] size_t num_observations_added() const { return num_observations_added_; }

  void ResetObservationCounter() { num_observations_added_ = 0; }

  void SetFailCalls(bool fail_calls) { fail_calls_ = fail_calls; }

 private:
  size_t num_observations_added_ = 0;
  bool fail_calls_ = false;
};

}  // namespace cobalt::observation_store::testing

#endif  // COBALT_SRC_OBSERVATION_STORE_FAKE_OBSERVATION_STORE_H_
