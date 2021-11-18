// Copyright 2021 The Fuchsia Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

#ifndef COBALT_SRC_PUBLIC_LIB_REGISTRY_IDENTIFIERS_H_
#define COBALT_SRC_PUBLIC_LIB_REGISTRY_IDENTIFIERS_H_

#include <stdint.h>

#include "src/lib/util/status_builder.h"

namespace cobalt::lib {

class ProjectIdentifier;
class CustomerIdentifier {
 public:
  explicit CustomerIdentifier(uint32_t customer_id) : customer_id_(customer_id) {}

  // Builder-style ProjectIdentifier constructor.
  [[nodiscard]] ProjectIdentifier ForProject(uint32_t project_id) const&;
  [[nodiscard]] ProjectIdentifier ForProject(uint32_t project_id) &&;

  [[nodiscard]] uint32_t customer_id() const { return customer_id_; }

  // Utility methods
  bool operator<(const CustomerIdentifier& o) const { return customer_id_ < o.customer_id_; }
  [[nodiscard]] virtual std::string ToString() const { return std::to_string(customer_id_); }

 private:
  uint32_t customer_id_;
};

class ProjectIdentifier {
 public:
  ProjectIdentifier(CustomerIdentifier customer, uint32_t project_id)
      : customer_(std::move(customer)), project_id_(project_id) {}

  [[nodiscard]] uint32_t customer_id() const { return customer_.customer_id(); }
  [[nodiscard]] const CustomerIdentifier& customer() const { return customer_; }
  [[nodiscard]] uint32_t project_id() const { return project_id_; }

  // Utility methods
  bool operator<(const ProjectIdentifier& o) const {
    return std::tuple(customer_id(), project_id_) < std::tuple(o.customer_id(), o.project_id_);
  }
  [[nodiscard]] std::string ToString() const {
    return customer_.ToString() + "-" + std::to_string(project_id_);
  }

 private:
  CustomerIdentifier customer_;
  uint32_t project_id_;
};

}  // namespace cobalt::lib

namespace cobalt::util {

#define ID_FORMATTER(ty, name)                                                 \
  template <>                                                                  \
  class ContextFormatter<ty> {                                                 \
   public:                                                                     \
    explicit ContextFormatter(const ty& v) : v_(v) {}                          \
    static inline std::string default_key() { return (name); }                 \
    inline void write_value(std::ostream& stream) { stream << v_.ToString(); } \
                                                                               \
   private:                                                                    \
    const ty& v_;                                                              \
  }

ID_FORMATTER(lib::CustomerIdentifier, "Customer");
ID_FORMATTER(lib::ProjectIdentifier, "Project");

}  // namespace cobalt::util

#endif  // COBALT_SRC_PUBLIC_LIB_REGISTRY_IDENTIFIERS_H_
