# SPDX-FileCopyrightText: The OpenArtifact Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# The binary is built by `make build` into _output/bin/<os>_<arch>/provider.
FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG TARGETOS
ARG TARGETARCH

COPY _output/bin/${TARGETOS}_${TARGETARCH}/provider /usr/local/bin/provider-openartifact

USER 65532
ENTRYPOINT ["provider-openartifact"]
