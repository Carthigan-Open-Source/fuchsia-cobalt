// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#include "src/public/lib/registry_identifiers.h"

namespace cobalt::lib {

ProjectIdentifier CustomerIdentifier::ForProject(uint32_t project_id) const& {
  return ProjectIdentifier(*this, project_id);
}

ProjectIdentifier CustomerIdentifier::ForProject(uint32_t project_id) && {
  return ProjectIdentifier(std::move(*this), project_id);
}

}  // namespace cobalt::lib
