FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY fonts/ ./fonts/
RUN CGO_ENABLED=0 go build -trimpath -o /office2pdf .

FROM scratch
COPY --from=build /office2pdf /office2pdf
USER 10001:10001
EXPOSE 3000
ENTRYPOINT ["/office2pdf"]
