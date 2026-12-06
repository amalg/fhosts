# fhosts Proxy Helper (Linux and macOS)

This is the native proxy helper required by the fhosts Firefox extension.

## Installation

1. Extract this archive into a folder you intend to keep, for example `~/.local/share/fhosts-proxy`.
2. macOS only: the helper is not notarised by Apple, so a downloaded copy is quarantined. After you
   have verified the download (see below), clear the flag:

   ```bash
   xattr -d com.apple.quarantine fhosts-proxy
   ```

3. Run `./install.sh`. It registers the helper for the current user.
4. Restart Firefox.

Firefox installed as a Snap or Flatpak may not be able to start native helpers.

## Verifying the download

Every release archive carries a signed build provenance record. With the GitHub CLI:

```bash
gh attestation verify fhosts-proxy_<version>_<system>-<arch>.tar.gz --repo amalg/fhosts
```

## Uninstallation

Run `./uninstall.sh`, then delete the folder.
