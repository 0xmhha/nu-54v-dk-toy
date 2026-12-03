cmake_minimum_required(VERSION 3.20)
project(nu54_p01_device_simulator C)

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
enable_testing()

set(FW_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../p01-device-firmware")
set(PROTO_C_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../../packages/protocol/c")
set(SECP_DIR "${FW_DIR}/third_party/secp256k1")
set(KECCAK_DIR "${FW_DIR}/third_party/keccak")

if(APPLE AND NOT OPENSSL_ROOT_DIR)
  execute_process(
    COMMAND brew --prefix openssl@3
    OUTPUT_VARIABLE OPENSSL_ROOT_DIR
    OUTPUT_STRIP_TRAILING_WHITESPACE
    ERROR_QUIET
  )
endif()
find_package(OpenSSL REQUIRED COMPONENTS SSL Crypto)

# ---- 1. Third-party crypto primitives (secp256k1 + Keccak) ----
add_library(nu54_sim_secp256k1 STATIC
  "${SECP_DIR}/src/secp256k1.c"
  "${SECP_DIR}/src/precomputed_ecmult.c"
  "${SECP_DIR}/src/precomputed_ecmult_gen.c"
)
target_include_directories(nu54_sim_secp256k1
  PUBLIC "${SECP_DIR}/include"
  PRIVATE "${SECP_DIR}/src"
)
target_compile_definitions(nu54_sim_secp256k1 PRIVATE
  ENABLE_MODULE_RECOVERY=1
  ENABLE_MODULE_ECDH=1
  ECMULT_WINDOW_SIZE=4
)

add_library(nu54_sim_keccak STATIC
  "${KECCAK_DIR}/Keccak-readable-and-compact.c"
)

# ---- 2. Actual P01 Firmware Core (ALL 53 core/src/*.c + 3 protocol/c/src/*.c) ----
# CRITICAL: core/include MUST precede packages/protocol/c/include so nu54_hw_v2.h is NOT shadowed!
set(NU54_FW_CORE_SOURCES
  "${FW_DIR}/core/src/nu54_accessory.c"
  "${FW_DIR}/core/src/nu54_adv_schedule.c"
  "${FW_DIR}/core/src/nu54_bip39.c"
  "${FW_DIR}/core/src/nu54_bip39_english.c"
  "${FW_DIR}/core/src/nu54_btc.c"
  "${FW_DIR}/core/src/nu54_btc48.c"
  "${FW_DIR}/core/src/nu54_button.c"
  "${FW_DIR}/core/src/nu54_cbor.c"
  "${FW_DIR}/core/src/nu54_eip712.c"
  "${FW_DIR}/core/src/nu54_evm_tx.c"
  "${FW_DIR}/core/src/nu54_firmware_power.c"
  "${FW_DIR}/core/src/nu54_frame.c"
  "${FW_DIR}/core/src/nu54_hd.c"
  "${FW_DIR}/core/src/nu54_hd_slot.c"
  "${FW_DIR}/core/src/nu54_hw_v2.c"
  "${FW_DIR}/core/src/nu54_install.c"
  "${FW_DIR}/core/src/nu54_keccak.c"
  "${FW_DIR}/core/src/nu54_links.c"
  "${FW_DIR}/core/src/nu54_local_approval.c"
  "${FW_DIR}/core/src/nu54_market_lab.c"
  "${FW_DIR}/core/src/nu54_order.c"
  "${FW_DIR}/core/src/nu54_owner.c"
  "${FW_DIR}/core/src/nu54_owner_finality.c"
  "${FW_DIR}/core/src/nu54_owner_finality_enroll.c"
  "${FW_DIR}/core/src/nu54_owner_finality_migrate.c"
  "${FW_DIR}/core/src/nu54_owner_finality_store.c"
  "${FW_DIR}/core/src/nu54_owner_limit_change.c"
  "${FW_DIR}/core/src/nu54_owner_limits.c"
  "${FW_DIR}/core/src/nu54_owner_limits_store.c"
  "${FW_DIR}/core/src/nu54_pilot.c"
  "${FW_DIR}/core/src/nu54_pin_attempt.c"
  "${FW_DIR}/core/src/nu54_pin_entry.c"
  "${FW_DIR}/core/src/nu54_recovery.c"
  "${FW_DIR}/core/src/nu54_rental_credential.c"
  "${FW_DIR}/core/src/nu54_rental_freeze.c"
  "${FW_DIR}/core/src/nu54_rental_journal.c"
  "${FW_DIR}/core/src/nu54_rental_registration.c"
  "${FW_DIR}/core/src/nu54_rental_retirement.c"
  "${FW_DIR}/core/src/nu54_running_firmware.c"
  "${FW_DIR}/core/src/nu54_secure.c"
  "${FW_DIR}/core/src/nu54_session.c"
  "${FW_DIR}/core/src/nu54_session_channel.c"
  "${FW_DIR}/core/src/nu54_session_limit.c"
  "${FW_DIR}/core/src/nu54_session_pay.c"
  "${FW_DIR}/core/src/nu54_session_setup.c"
  "${FW_DIR}/core/src/nu54_session_util.c"
  "${FW_DIR}/core/src/nu54_sig.c"
  "${FW_DIR}/core/src/nu54_siwe.c"
  "${FW_DIR}/core/src/nu54_solana.c"
  "${FW_DIR}/core/src/nu54_spend_accounts.c"
  "${FW_DIR}/core/src/nu54_spending.c"
  "${FW_DIR}/core/src/nu54_vault.c"
  "${FW_DIR}/core/src/nu54_xrpl.c"
  "${PROTO_C_DIR}/src/nu54_quote_v2.c"
  "${PROTO_C_DIR}/src/nu54_transport_v2.c"
  "${PROTO_C_DIR}/src/nu54_transport_v2_openssl.c"
)

add_library(nu54_fw_core STATIC ${NU54_FW_CORE_SOURCES})
target_include_directories(nu54_fw_core BEFORE PUBLIC
  "${FW_DIR}/core/include"
  "${PROTO_C_DIR}/include"
)
target_link_libraries(nu54_fw_core PUBLIC
  nu54_sim_secp256k1
  nu54_sim_keccak
  OpenSSL::SSL
  OpenSSL::Crypto
)
target_compile_options(nu54_fw_core PRIVATE -Wall -Wextra -Werror)

# ---- 3. 6 C-HAL Subsystems + Real app/src/{status_led.c, device_spending_hd.c} ----
add_library(nu54_sim_hal STATIC
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/hal_clock_timer.c"
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/hal_psa_its.c"
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/hal_psa_crypto.c"
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/hal_gpio_panel.c"
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/hal_ble_gatt.c"
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/hal_ipc_ndjson.c"
  "${FW_DIR}/app/src/status_led.c"
  "${FW_DIR}/app/src/device_spending_hd.c"
)
target_include_directories(nu54_sim_hal BEFORE PUBLIC
  "${CMAKE_CURRENT_SOURCE_DIR}/hal/include"
  "${FW_DIR}/core/include"
  "${FW_DIR}/app/src"
  "${PROTO_C_DIR}/include"
)
target_compile_definitions(nu54_sim_hal PUBLIC
  CONFIG_NU54_SPENDING_PROFILE=1
  CONFIG_NU54_SPENDING_HD=1
  CONFIG_NU54_HW_V2=1
)
target_link_libraries(nu54_sim_hal PUBLIC
  nu54_fw_core
  OpenSSL::Crypto
)
target_compile_options(nu54_sim_hal PRIVATE -Wall -Wextra -Werror)

# ---- 4. Native C-HAL Simulator Binary (`nu54_fw_sim`) ----
add_executable(nu54_fw_sim
  "${CMAKE_CURRENT_SOURCE_DIR}/sim_main.c"
)
target_link_libraries(nu54_fw_sim PRIVATE nu54_sim_hal)
target_compile_options(nu54_fw_sim PRIVATE -Wall -Wextra -Werror)

# ---- 5. C-HAL Unit Tests (`c_hal_unit`) ----
add_executable(c_hal_unit
  "${CMAKE_CURRENT_SOURCE_DIR}/test/c_hal_unit.c"
)
target_link_libraries(c_hal_unit PRIVATE nu54_sim_hal)
target_compile_options(c_hal_unit PRIVATE -Wall -Wextra -Werror)
add_test(NAME c_hal_unit COMMAND c_hal_unit)
