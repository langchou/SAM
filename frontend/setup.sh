#!/bin/bash
set -e
cd "$(dirname "$0")"
npm install
echo "Dependencies installed. Run 'npm run build' to verify."
