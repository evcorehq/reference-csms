# The container image of the reference CSMS.
#
# The build stage compiles a static binary; the final image holds only that
# binary and the CA certificates.
ARG GO_VERSION=1.26

FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
    -o /out/reference-csms ./cmd/reference-csms

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/reference-csms /reference-csms
USER nonroot:nonroot
# The operator API (OCPP_OPERATOR_API_LISTEN_ADDRESS) and the Decider service
# (OCPP_DECIDER_LISTEN_ADDRESS).
EXPOSE 8081 8082
ENTRYPOINT ["/reference-csms"]
