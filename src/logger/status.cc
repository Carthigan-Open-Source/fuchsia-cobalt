// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/logger/status.h"

namespace cobalt::logger {

Status StatusFromUtilStatus(const util::Status &s) {
  switch (s.error_code()) {
    case util::StatusCode::OK:
      return kOK;
    case util::StatusCode::INVALID_ARGUMENT:
      return kInvalidArguments;
    case util::StatusCode::RESOURCE_EXHAUSTED:
      return kFull;
    case util::StatusCode::OUT_OF_RANGE:
    case util::StatusCode::FAILED_PRECONDITION:
      return kInvalidConfig;
    case util::StatusCode::CANCELLED:
    case util::StatusCode::UNKNOWN:
    case util::StatusCode::DEADLINE_EXCEEDED:
    case util::StatusCode::NOT_FOUND:
    case util::StatusCode::ALREADY_EXISTS:
    case util::StatusCode::PERMISSION_DENIED:
    case util::StatusCode::ABORTED:
    case util::StatusCode::UNIMPLEMENTED:
    case util::StatusCode::INTERNAL:
    case util::StatusCode::UNAVAILABLE:
    case util::StatusCode::DATA_LOSS:
    case util::StatusCode::UNAUTHENTICATED:
    default:
      return kOther;
  }
}

}  // namespace cobalt::logger
