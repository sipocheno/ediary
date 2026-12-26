cask "ediary" do
  arch arm: "arm64", intel: "amd64"

  version "7.0.0"
  sha256 arm:   "REPLACE_WITH_ARM64_DMG_SHA256",
         intel: "REPLACE_WITH_AMD64_DMG_SHA256"

  url "https://github.com/sipocheno/ediary/releases/download/v#{version}/ediary-v#{version}-darwin-#{arch}.dmg"
  name "ediary"
  desc "Local-first desktop academic diary and study planner"
  homepage "https://sipocheno.github.io/ediary/"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on macos: ">= :ventura"
  app "ediary.app"

  # Remove quarantine flag for ad-hoc signed community releases (not needed once Developer ID notarized).
  postflight do
    system_command "/usr/bin/xattr",
                   args: ["-cr", "#{appdir}/ediary.app"],
                   sudo: false
  end

  zap trash: [
    "~/.config/ediary",
    "~/Library/Application Support/ediary",
    "~/Library/Caches/ediary",
  ]
end
