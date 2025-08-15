# syntax=docker/dockerfile:1

# Build-time arguments (can be set per image build)
ARG GAME=minecraft
ARG MODID=default-mod-id
ARG JAVA_VERSION=17
ARG MOD_NAME="Unknown Mod"
ARG DOWNLOAD_URL=""
ARG FILE_HASH=""
ARG GAME_VERSION="1.21.1"

# Base image selection
FROM gopteran/docker-${GAME}:java-${JAVA_VERSION}

# Runtime environment variables from API response
ENV MODID=${MODID} \
    MOD_NAME=${MOD_NAME} \
    DOWNLOAD_URL=${DOWNLOAD_URL} \
    FILE_HASH=${FILE_HASH} \
    GAME_VERSION=${GAME_VERSION}

# Entrypoint is already baked in the base image
# Pass relevant variables to the baked-in scripts
ENTRYPOINT [ "/usr/local/bin/get-started.sh" ]
