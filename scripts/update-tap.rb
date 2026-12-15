# Update only the version and checksums in the existing, hand-maintained cask.
require "base64"
require "json"
require "open3"

tag, manifest = ARGV
abort "Expected a stable release tag" unless /\Av\d+\.\d+\.\d+\z/.match?(tag)
version = tag.delete_prefix("v")
endpoint = "repos/coreaiutils/homebrew-tap/contents/Casks/mcptray.rb"
data = JSON.parse(IO.popen(["gh", "api", endpoint], &:read))
cask = Base64.decode64(data.fetch("content"))
current = cask[/^  version "([\d.]+)"$/, 1] or abort "Missing cask version"
abort "Refusing to downgrade the tap" if Gem::Version.new(current) > Gem::Version.new(version)

checksums = File.readlines(manifest).to_h { |line| line.split.reverse }
cask.sub!(%Q(version "#{current}"), %Q(version "#{version}"))
%w[darwin_universal linux_amd64 linux_arm64].each do |platform|
  digest = checksums.fetch("mcptray_#{version}_#{platform}.tar.gz")
  abort "Invalid SHA-256" unless /\A[0-9a-f]{64}\z/.match?(digest)
  pattern = /sha256 "[0-9a-f]{64}"(?=\s+url "[^"]+_#{platform}\.tar\.gz")/
  abort "Missing #{platform} in cask" unless cask.sub!(pattern, %Q(sha256 "#{digest}"))
end

exit if cask == Base64.decode64(data.fetch("content"))
payload = { message: "Update mcptray to #{version}", sha: data.fetch("sha"),
            content: Base64.strict_encode64(cask) }
_, status = Open3.capture2("gh", "api", "--method", "PUT", endpoint, "--input", "-",
                           stdin_data: JSON.generate(payload))
abort "Tap update failed" unless status.success?
