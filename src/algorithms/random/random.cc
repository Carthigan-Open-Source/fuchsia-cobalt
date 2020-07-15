#include "src/algorithms/random/random.h"

#include <openssl/rand.h>

namespace cobalt {

SecureRandomNumberGenerator::SecureRandomNumberGenerator() : next_number_(buffer_size_) {}

SecureRandomNumberGenerator::result_type SecureRandomNumberGenerator::operator()() {
  if (next_number_ >= buffer_size_) {
    next_number_ = 0;
    RAND_bytes(reinterpret_cast<uint8_t*>(buffer_), sizeof(buffer_));
  }

  return buffer_[next_number_++];
}

}  // namespace cobalt
