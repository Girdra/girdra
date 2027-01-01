# Recipes for the maintainer. `just` lists them.

default:
    @just --list

# Open a temporary SSH tunnel to the MongoDB of a Swarm stack, for Compass or mongosh.
# It needs the untracked file .connect-db.env: copy .connect-db.env.example and fill it in.
connect-db:
    ./scripts/connect-db.sh
