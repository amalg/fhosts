# Where Firefox looks for per-user native messaging manifests. Sourced by the install scripts.
case "$(uname -s)" in
  Darwin) host_dir="$HOME/Library/Application Support/Mozilla/NativeMessagingHosts" ;;
  Linux) host_dir="$HOME/.mozilla/native-messaging-hosts" ;;
  *)
    echo "unsupported system: $(uname -s)" >&2
    exit 1
    ;;
esac
manifest="$host_dir/fhosts_proxy.json"
