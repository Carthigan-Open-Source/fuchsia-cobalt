// Copyright 2022 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOCAL_AGGREGATION_AGGREGATION_PROCEDURES_AT_LEAST_ONCE_STRING_AGGREGATION_PROCEDURE_H_
#define COBALT_SRC_LOCAL_AGGREGATION_AGGREGATION_PROCEDURES_AT_LEAST_ONCE_STRING_AGGREGATION_PROCEDURE_H_

#include <optional>
#include <set>
#include <vector>

#include "src/local_aggregation/aggregation_procedures/aggregation_procedure.h"
#include "src/public/lib/statusor/statusor.h"
#include "src/registry/report_definition.pb.h"

namespace cobalt::local_aggregation {

class AtLeastOnceStringAggregationProcedure : public AggregationProcedure {
 public:
  explicit AtLeastOnceStringAggregationProcedure(const MetricDefinition &metric,
                                                 const ReportDefinition &report);

  void UpdateAggregateData(const logger::EventRecord &event_record, AggregateData &aggregate_data,
                           AggregationPeriodBucket &bucket) override;

  void MergeAggregateData(AggregateData &merged_aggregate_data,
                          const AggregateData &aggregate_data) override;

  [[nodiscard]] std::string DebugString() const override;
  [[nodiscard]] bool IsDaily() const override { return true; }
  // Call observation generation more frequently so that data can be sent as soon as possible.
  [[nodiscard]] bool IsExpedited() const override { return is_expedited_; }
  void ObservationsCommitted(ReportAggregate &aggregate, util::TimeInfo info,
                             std::optional<uint64_t> system_profile_hash) const override;

  lib::statusor::StatusOr<std::unique_ptr<Observation>> GenerateSingleObservation(
      const std::vector<AggregateDataToGenerate> &buckets,
      const std::set<std::vector<uint32_t>> &event_vectors,
      const util::TimeInfo &time_info) override;

 protected:
  [[nodiscard]] bool CanUpdateAggregateData(const logger::EventRecord &event_record,
                                            const AggregationPeriodBucket &bucket) const override;

  [[nodiscard]] bool HasAggregateData(const AggregateData &aggregate_data) const override;

 private:
  bool is_expedited_;
  uint32_t string_buffer_max_;
};

}  // namespace cobalt::local_aggregation

#endif  // COBALT_SRC_LOCAL_AGGREGATION_AGGREGATION_PROCEDURES_AT_LEAST_ONCE_STRING_AGGREGATION_PROCEDURE_H_
