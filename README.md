# flamingo

A terminal viewer for recorded profiles, drawn on the GPU with
[ntspanmap](https://nimbleterminal.dev/ntspanmap). It is an exploration.

It reads Firefox Profiler JSON, which [Chronon](https://github.com/hudson-trading/chronon)
writes with `chronon run … --format gecko`, or from a recorded profile with
`chronon replay profile.bin -f gecko -o profile.json`. Record without
`--gecko-skip-idle`: the viewer cannot tell that idle samples were dropped.

    flamingo profile.json
