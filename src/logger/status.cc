// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/logger/status.h"

namespace cobalt::logger {

Status StatusFromUtilStatus(const ::cobalt::Status &s) {
  switch (s.error_code()) {
    case StatusCode::OK:
      return kOK;
    case StatusCode::INVALID_ARGUMENT:
      return kInvalidArguments;
    case StatusCode::RESOURCE_EXHAUSTED:
      return kFull;
    case StatusCode::OUT_OF_RANGE:
    case StatusCode::FAILED_PRECONDITION:
      return kInvalidConfig;
    case StatusCode::CANCELLED:
    case StatusCode::UNKNOWN:
    case StatusCode::DEADLINE_EXCEEDED:
    case StatusCode::NOT_FOUND:
    case StatusCode::ALREADY_EXISTS:
    case StatusCode::PERMISSION_DENIED:
    case StatusCode::ABORTED:
    case StatusCode::UNIMPLEMENTED:
    case StatusCode::INTERNAL:
    case StatusCode::UNAVAILABLE:
    case StatusCode::DATA_LOSS:
    case StatusCode::UNAUTHENTICATED:
    default:
      return kOther;
  }
}

}  // namespace cobalt::logger
