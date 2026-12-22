FROM docker.io/library/debian:bookworm-slim@sha256:98f4b71de414932439ac6ac690d7060df1f27161073c5036a7553723881bffbe

# Install system dependencies
RUN apt-get update -qq && \
    apt-get install -y -qq curl jq ca-certificates git bsdmainutils && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

# Install kubectl
RUN curl -LO "https://dl.k8s.io/release/v1.28.0/bin/linux/amd64/kubectl" && \
    chmod +x kubectl && \
    mv kubectl /usr/local/bin/

# Install foundry
RUN curl -L https://foundry.paradigm.xyz | bash && \
    /root/.foundry/bin/foundryup

# Add foundry to PATH
ENV PATH="/root/.foundry/bin:$PATH"

# Configuration values baked in at build time via Tiltfile build_args
ARG DELEGATED_CONFIG=""
ARG WEB_HOST="guardian-0.guardian"
ARG NAMESPACE="wormhole"
ENV DELEGATED_CONFIG=$DELEGATED_CONFIG
ENV WEB_HOST=$WEB_HOST
ENV NAMESPACE=$NAMESPACE

# Copy setup script and what it needs to sign the governance VAA
COPY scripts/delegated-guardian-set-preset.sh scripts/sign-devnet-governance-vaa.sh scripts/devnet-consts.json /scripts/
RUN chmod +x /scripts/delegated-guardian-set-preset.sh /scripts/sign-devnet-governance-vaa.sh

# Create a simple health check
HEALTHCHECK CMD echo "setup-ready"

# Default command
CMD ["/bin/bash"]