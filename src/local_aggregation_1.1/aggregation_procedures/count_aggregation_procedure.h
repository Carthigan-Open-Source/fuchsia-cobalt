// Copyright 2020 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_COUNT_AGGREGATION_PROCEDURE_H_
#define COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_COUNT_AGGREGATION_PROCEDURE_H_

#include "src/lib/statusor/statusor.h"
#include "src/local_aggregation_1.1/aggregation_procedures/aggregation_procedure.h"

namespace cobalt::local_aggregation {

class CountAggregationProcedure : public AggregationProcedure {
 public:
  void UpdateAggregate(const logger::EventRecord &event_record,
                       ReportAggregate *aggregate) override;

  lib::statusor::StatusOr<std::unique_ptr<Observation>> GenerateObservation(
      const TimeInfo &time_info, const logger::Encoder *encoder,
      ReportAggregate *aggregate) override;

  [[nodiscard]] std::string DebugString() const override;
};

}  // namespace cobalt::local_aggregation

#endif  // COBALT_SRC_LOCAL_AGGREGATION_1_1_AGGREGATION_PROCEDURES_COUNT_AGGREGATION_PROCEDURE_H_
