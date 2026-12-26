%% BEAM Mode Erlang/OTP FFI Implementation
-module(platform_ffi).
-export([target_name/0, runtime_info/0]).

target_name() ->
    <<"erlang"/utf8>>.

runtime_info() ->
    Rel = erlang:list_to_binary(erlang:system_info(otp_release)),
    <<"BEAM Virtual Machine (Erlang/OTP ", Rel/binary, ")"/utf8>>.
