// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_AGGREGATION_PROCEDURE_H_
#define COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_AGGREGATION_PROCEDURE_H_

#include <cstdint>
#include <string>

#include "src/lib/statusor/statusor.h"
#include "src/local_aggregation_1.1/local_aggregation.pb.h"
#include "src/logger/encoder.h"
#include "src/logger/event_record.h"
#include "src/logging.h"
#include "src/pb/event.pb.h"
#include "src/pb/observation2.pb.h"
#include "src/registry/metric_definition.pb.h"
#include "src/registry/report_definition.pb.h"

namespace cobalt::local_aggregation {

// AggregationProcedure is the abstract interface for aggregation logic.
//
// For each local aggregation procedure, there should be an implementation of this class.
//
// An AggregationProcedure should not have any of its own state. Its role is to update the state
// within the instance of ReportAggregate it is passed in UpdateAggregate() and
// MaybeGenerateObservation().
//
// See Also:
// * LocalAggregation calls UpdateAggregate() whenever AddEvent() is called.
// * ObservationGenerator calls MaybeGenerateObservation() on a regular schedule (~once per hour).
class AggregationProcedure {
 public:
  // A struct for passing time information to MaybeGenerateObservation()
  struct TimeInfo {
    uint32_t day_index;
    uint32_t hour_id;
  };

  AggregationProcedure() = default;
  virtual ~AggregationProcedure() = default;

  // AggregationProcedure::Get returns the appropriate AggregationProcedure for the given
  // metric/report.
  //
  // A return value of nullptr should be interpreted as a report that is not supported by cobalt 1.1
  // (perhaps a cobalt 1.0 metric/report)
  static std::unique_ptr<AggregationProcedure> Get(const MetricDefinition &metric,
                                                   const ReportDefinition &report);

  // UpdateAggregate takes an |event_record| and adds it to the given |aggregate| object according
  // to the aggregation procedure implemented by this instance of AggregationProcedure.
  //
  // |event_record|: The event that needs to be added to the aggregate.
  // |aggregate|: A mutable ReportAggregate object.
  virtual void UpdateAggregate(const logger::EventRecord &event_record,
                               ReportAggregate *aggregate) = 0;

  // GeneratedObservations maps day indices to a list of observations.
  using GeneratedObservations = std::map<uint32_t, std::vector<std::unique_ptr<Observation2>>>;

  // GenerateObservations generates zero or more observations for the given report.
  //
  // A non-ok Status means there was an error at some point while generating observations. An empty
  // map simply means that no observations needed to be generated.
  //
  // |time_info|: Time period for which this observation should be generated.
  // |encoder|: An instance of logger::Encoder that should be used to encode the observations.
  // |aggregate|: A mutable ReportAggregate object.
  //
  // Note: This function should maintain only the minimum amount of data required to generate future
  // observations. If the ReportAggregate contains data points that cannot be useful for any future
  // observations, they should be deleted.
  virtual lib::statusor::StatusOr<GeneratedObservations> GenerateObservations(
      const TimeInfo &time_info, const logger::Encoder *encoder, ReportAggregate *aggregate) = 0;

  [[nodiscard]] virtual std::string DebugString() const = 0;
};

class UnimplementedAggregationProcedure : public AggregationProcedure {
 public:
  explicit UnimplementedAggregationProcedure(std::string name) : name_(std::move(name)) {}
  ~UnimplementedAggregationProcedure() override = default;

  void UpdateAggregate(const logger::EventRecord & /* event_record */,
                       ReportAggregate * /* aggregate */) override {
    LOG(ERROR) << "UpdateAggregate is UNIMPLEMENTED for " << DebugString();
  }

  lib::statusor::StatusOr<GeneratedObservations> GenerateObservations(
      const TimeInfo & /* time_info */, const logger::Encoder * /* encoder */,
      ReportAggregate * /* aggregate */) override {
    LOG(ERROR) << "MaybeGenerateObservation is UNIMPLEMENTED for " << DebugString();

    return GeneratedObservations();
  }

  [[nodiscard]] std::string DebugString() const override {
    return absl::StrCat(name_, " (Unimplemented)");
  }

 private:
  std::string name_;
};

}  // namespace cobalt::local_aggregation

#endif  // COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_AGGREGATION_PROCEDURE_H_
