// Copyright 2017 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_LOGGING_H_
#define COBALT_SRC_LOGGING_H_

#ifdef HAVE_GLOG
#include <glog/logging.h>

#define INIT_LOGGING(val)                  \
  {                                        \
    google::InitGoogleLogging(val);        \
    google::InstallFailureSignalHandler(); \
  }

#define LOG_AT_POS(file, line, severity) \
  ::google::LogMessage(file, line, google::GLOG_##severity).stream()

#elif defined(__Fuchsia__)
#include <lib/syslog/cpp/macros.h>

#define INIT_LOGGING(val)

#define VLOG(verboselevel) FX_VLOGST(verboselevel, "core")
#define LOG(level) FX_LOGST(level, "core")
#define LOG_FIRST_N(verboselevel, n) FX_LOGST_FIRST_N(verboselevel, n, "core")
#define LOG_AT_POS(file, line, severity)                                                          \
  FX_LAZY_STREAM(                                                                                 \
      ::syslog::LogMessage(::syslog::LOG_SEVERITY_AND_ID_##severity, file, line, nullptr, "core") \
          .stream(),                                                                              \
      FX_LOG_IS_ON(severity))

#define CHECK(condition) FX_CHECKT(condition, "core")
#define CHECK_EQ(val1, val2) FX_CHECKT((val1 == val2), "core")
#define CHECK_NE(val1, val2) FX_CHECKT((val1 != val2), "core")
#define CHECK_LE(val1, val2) FX_CHECKT((val1 <= val2), "core")
#define CHECK_LT(val1, val2) FX_CHECKT((val1 < val2), "core")
#define CHECK_GE(val1, val2) FX_CHECKT((val1 >= val2), "core")
#define CHECK_GT(val1, val2) FX_CHECKT((val1 > val2), "core")

#else
#error "Either HAVE_GLOG or __Fuchsia__ must be defined"
#endif

#endif  // COBALT_SRC_LOGGING_H_
