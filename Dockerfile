FROM golang:1.27-alpine

# The maps database; SOURCES, when set, names a map sources file (see the
# README), mounted into the container with any raster folders it names.
ENV DB_ENGINE=mysql
ENV DB_HOST=10.0.105.2
ENV DB_PORT=3308
ENV SOURCES=

WORKDIR /app

RUN apk add --no-cache gcc musl-dev geos-dev

COPY go.mod go.sum ./
RUN go mod download

COPY . /app
RUN go build -buildvcs=false -o go-uk-maps .

EXPOSE 8080

CMD ["sh", "-c", "/app/go-uk-maps -dbengine $DB_ENGINE -dbhost $DB_HOST -dbport $DB_PORT ${SOURCES:+-sources $SOURCES}"]
