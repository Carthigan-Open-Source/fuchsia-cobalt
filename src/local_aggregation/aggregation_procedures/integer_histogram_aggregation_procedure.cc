// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/local_aggregation/aggregation_procedures/integer_histogram_aggregation_procedure.h"

#include <format>
#include <limits>
#include <tuple>

#include "src/lib/client/cpp/buckets_config.h"
#include "src/local_aggregation/aggregation_procedures/aggregation_procedure.h"
#include "src/logger/encoder.h"
#include "src/pb/event.pb.h"
#include "src/pb/observation.pb.h"
#include "src/registry/metric_definition.pb.h"
#include "src/registry/report_definition.pb.h"

namespace cobalt::local_aggregation {

IntegerHistogramAggregationProcedure::IntegerHistogramAggregationProcedure(
    const MetricDefinition &metric, const ReportDefinition &report)
    : HourlyAggregationProcedure(metric, report),
      integer_buckets_(config::IntegerBucketConfig::CreateFromProto(
          (metric.has_int_buckets()) ? metric.int_buckets() : report.int_buckets())) {}

void IntegerHistogramAggregationProcedure::UpdateAggregateData(
    const logger::EventRecord &event_record, AggregateData &aggregate_data,
    AggregationPeriodBucket & /*bucket*/) {
  switch (metric_type()) {
    case MetricDefinition::INTEGER: {
      const IntegerEvent &int_event = event_record.event()->integer_event();

      ::google::protobuf::Map<uint32_t, int64_t> *histogram =
          aggregate_data.mutable_integer_histogram()->mutable_histogram();
      uint32_t index = integer_buckets_->BucketIndex(int_event.value());

      (*histogram)[index] += 1;
    } break;
    case MetricDefinition::INTEGER_HISTOGRAM: {
      const IntegerHistogramEvent &int_histogram_event =
          event_record.event()->integer_histogram_event();

      ::google::protobuf::Map<uint32_t, int64_t> *histogram =
          aggregate_data.mutable_integer_histogram()->mutable_histogram();
      for (const HistogramBucket &bucket : int_histogram_event.buckets()) {
        int64_t current = (*histogram)[bucket.index()];
        uint64_t added = bucket.count();
        if (added > static_cast<uint64_t>(std::numeric_limits<int64_t>::max()) ||
            current > std::numeric_limits<int64_t>::max() - static_cast<int64_t>(added)) {
          LOG(WARNING) << std::format(
              "Local aggregate has overflowed for {} while adding bucket count={} to existing "
              "count={}. Capping at int64 max.",
              event_record.GetLogDetails(), added, current);
          (*histogram)[bucket.index()] = std::numeric_limits<int64_t>::max();
        } else {
          (*histogram)[bucket.index()] += static_cast<int64_t>(added);
        }
      }
    } break;
    default:
      LOG(ERROR) << DebugString() << ": Saw unexpected type case "
                 << event_record.event()->type_case();
  }
}

void IntegerHistogramAggregationProcedure::MergeAggregateData(AggregateData &merged_aggregate_data,
                                                              const AggregateData &aggregate_data) {
  for (const auto &[index, count] : aggregate_data.integer_histogram().histogram()) {
    (*merged_aggregate_data.mutable_integer_histogram()->mutable_histogram())[index] += count;
  }
}

lib::statusor::StatusOr<std::unique_ptr<Observation>>
IntegerHistogramAggregationProcedure::GenerateHourlyObservation(
    const AggregateDataToGenerate &bucket) {
  std::vector<std::tuple<std::vector<uint32_t>, std::vector<std::tuple<uint32_t, int64_t>>>> data;
  data.reserve(bucket.aggregate_data.size());

  for (const EventCodesAggregateData &aggregate_data : bucket.aggregate_data) {
    std::vector<std::tuple<uint32_t, int64_t>> histogram;
    for (const auto &[key, value] : aggregate_data.data().integer_histogram().histogram()) {
      histogram.emplace_back(key, value);
    }
    std::vector<uint32_t> event_codes(aggregate_data.event_codes().begin(),
                                      aggregate_data.event_codes().end());
    data.emplace_back(event_codes, histogram);
  }

  if (data.empty()) {
    return {nullptr};
  }

  return logger::encoder::EncodeIndexHistogramObservation(data);
}

std::string IntegerHistogramAggregationProcedure::DebugString() const {
  return "INTEGER_HISTOGRAM";
}

}  // namespace cobalt::local_aggregation
