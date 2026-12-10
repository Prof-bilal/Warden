# Draft formula for the Warden tap. Beta version and hashes must be refreshed
# from the stable v0.2.0 release before any Homebrew Core submission.
class Warden < Formula
  desc "Deny-by-default sandbox for AI agents, MCP servers, and local AI tools"
  homepage "https://warden.blog/"
  version "0.2.0-beta.12"
  license "MIT"

  livecheck do
    url :stable
    strategy :github_latest
    regex(/^v?(\d+(?:\.\d+)+)$/i)
  end

  on_macos do
    on_intel do
      url "https://github.com/Prof-bilal/Warden/releases/download/v0.2.0-beta.12/warden-darwin-amd64"
      sha256 "17021639b85ffcc1430dd9b05a5ca1d17cf4948f288861e894fc3f682197705e"
    end
    on_arm do
      url "https://github.com/Prof-bilal/Warden/releases/download/v0.2.0-beta.12/warden-darwin-arm64"
      sha256 "937fc84df2ecd9e18e9c26499422091e903b2deeee96384145eec81649f5496e"
    end
  end

  def install
    bin.install Dir["warden-darwin-*"].first => "warden"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/warden --version")
  end
end
