// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOCAL_AGGREGATION_1_1_LOCAL_AGGREGATE_STORAGE_LOCAL_AGGREGATE_STORAGE_H_
#define COBALT_SRC_LOCAL_AGGREGATION_1_1_LOCAL_AGGREGATE_STORAGE_LOCAL_AGGREGATE_STORAGE_H_

#include <mutex>

#include "src/lib/statusor/statusor.h"
#include "src/lib/util/file_system.h"
#include "src/local_aggregation_1_1/local_aggregation.pb.h"
#include "src/logger/internal_metrics.h"
#include "src/logger/logger_interface.h"
#include "src/logger/project_context_factory.h"
#include "src/public/lib/registry_identifiers.h"
#include "src/public/lib/status.h"

namespace cobalt::local_aggregation {
// LocalAggregateStorage is the generic interface for storing MetricAggregates.
//
// Different systems perform better with different implementations of this class, so it is up to
// the embedder to chose which StorageStrategy is best.
class LocalAggregateStorage {
 public:
  enum class StorageStrategy {
    // Use the ImmediateLocalAggregateStorage implementation. This method writes to disk
    // synchronously after each call to SaveMetricAggregate.
    Immediate,

    // Use the DelayedLocalAggregateStorage implementation. This method is best used on embeddings
    // where writes to disk are slow, or write amplification is an issue.
    Delayed,
  };

  // MetricAggregateRef contains a pointer to the requested MetricAggregate, as well as
  // unique_lock that holds the mutex for the LocalAggregateStorage it came from.
  class MetricAggregateRef {
   public:
    MetricAggregateRef(lib::MetricIdentifier metric, MetricAggregate *aggregate,
                       LocalAggregateStorage *self, std::mutex &mutex)
        : metric_(metric), aggregate_(aggregate), self_(self), lock_(mutex) {}

    MetricAggregateRef(lib::MetricIdentifier metric, MetricAggregate *aggregate,
                       LocalAggregateStorage *self, std::unique_lock<std::mutex> mutex_lock)
        : metric_(metric), aggregate_(aggregate), self_(self), lock_(std::move(mutex_lock)) {}

    // Returns the pointer to the contained MetricAggregate
    MetricAggregate *aggregate() { return aggregate_; }

    // Store the filtered SystemProfile in the aggregate storage.
    // This must be called for any system_profile_hash values that are added to the MetricAggregate
    // data, after adding them to the aggregate data, and before calling Save.
    void StoreFilteredSystemProfile(uint64_t system_profile_hash,
                                    const SystemProfile &filtered_system_profile) {
      self_->StoreFilteredSystemProfile(system_profile_hash, filtered_system_profile);
    }

    // Retrieve the filtered SystemProfile from the aggregate storage.
    // This can be called for any system_profile_hash values that are present in the MetricAggregate
    // data, as long as the unique_lock in the MetricAggregateRef is being held.
    [[nodiscard]] lib::statusor::StatusOr<SystemProfile> RetrieveFilteredSystemProfile(
        uint64_t system_profile_hash) const {
      return self_->RetrieveFilteredSystemProfile(system_profile_hash);
    }

    // Triggers the source LocalAggregateStorage to save the given MetricAggregate.
    Status Save() { return self_->SaveMetricAggregate(metric_); }

   private:
    lib::MetricIdentifier metric_;

    MetricAggregate *aggregate_;
    LocalAggregateStorage *self_;
    std::unique_lock<std::mutex> lock_;
  };

  // New is the expected way to construct LocalAggregateStorage objects. Depending on which
  // StorageStrategy is supplied, a different implementation of LocalAggregateStorage will be
  // used.
  static std::unique_ptr<LocalAggregateStorage> New(
      StorageStrategy strategy, std::string base_directory, util::FileSystem *fs,
      const logger::ProjectContextFactory *global_project_context_factory);

  // MigrateStoredData updates the existing data in the metric to reflect changes that have
  // occurred. Changes that are migrated include:
  // - data that is using deprecated fields, is migrated to use the new fields
  // - data is migrated to reflect registry changes that change the way data is stored
  // Returns true if the data was changed.
  static bool MigrateStoredData(MetricAggregate &metric);

  // GetMetricAggregate returns a pointer to the live, mutable MetricAggregate that was requested.
  // If no such aggregate exists, nullptr will be returned.
  //
  // Note: After modifying the MetricAggregate returned by this function, the user is expected to
  // call 'SaveMetricAggregate' so that the modified values can be persisted to disk.
  virtual lib::statusor::StatusOr<MetricAggregateRef> GetMetricAggregate(
      lib::MetricIdentifier metric) = 0;

  // GarbageCollection is called periodically to allow the storage to garbage collect any unneeded
  // data.
  //
  // TODO(fxbug.dev/91520): implement this method in sub-classes and make this pure virtual.
  virtual Status GarbageCollection() { return Status::OkStatus(); }

  // When DeleteData is called, all aggregated data should be deleted and written to disk
  // immediately.
  virtual void DeleteData() = 0;

  virtual void ResetInternalMetrics(logger::InternalMetrics *internal_metrics) = 0;

  // Trigger the shut down procedures for the local_aggregate_storage instance.
  virtual void ShutDown() = 0;

  virtual ~LocalAggregateStorage() = default;

 protected:
  // StoreFilteredSystemProfile ensures that a filtered SystemProfile is present in the aggregate
  // storage data.
  //
  // This must be called after modifying the MetricAggregate returned by GetMetricAggregate, to add
  // the use of the system_profile_hash, and before calling SaveMetricAggregate. It must be called
  // while a MetricAggregateRef continues to hold the mutex for the LocalAggregateStorage it came
  // from.
  //
  // LocalAggregateStorage implementations should implement periodic garbage collection of unused
  // SystemProfiles from the store. When there are no outstanding MetricAggregateRef locks, any
  // system_profile_hash values that don't appear in any MetricAggregates can be removed.
  //
  // TODO(fxbug.dev/91520): implement this method in sub-classes and make this pure virtual.
  virtual void StoreFilteredSystemProfile(uint64_t system_profile_hash,
                                          const SystemProfile &filtered_system_profile) {}

  // RetrieveFilteredSystemProfile loads a filtered SystemProfile that is present in the aggregates
  // from the storage data.
  //
  // This must be called while a MetricAggregateRef continues to hold the mutex for the
  // LocalAggregateStorage it came from.
  //
  // TODO(fxbug.dev/91520): implement this method in sub-classes and make this pure virtual.
  [[nodiscard]] virtual lib::statusor::StatusOr<SystemProfile> RetrieveFilteredSystemProfile(
      uint64_t system_profile_hash) const {
    return Status(StatusCode::UNIMPLEMENTED,
                  "RetrieveFilteredSystemProfile is not yet implemented");
  }

  // SaveMetricAggregate writes the current state of the MetricAggregate for the given
  // (customer, project, metric) tuple to disk.
  //
  // Note: This should be called after modifying the MetricAggregate returned by
  // GetMetricAggregate.
  virtual Status SaveMetricAggregate(lib::MetricIdentifier metric) = 0;
};

}  // namespace cobalt::local_aggregation

#endif  // COBALT_SRC_LOCAL_AGGREGATION_1_1_LOCAL_AGGREGATE_STORAGE_LOCAL_AGGREGATE_STORAGE_H_
