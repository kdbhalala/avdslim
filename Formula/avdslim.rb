class Avdslim < Formula
  desc "Cut Android emulator (AVD) host RAM from ~8.5 GB to ~2.5 GB on Apple Silicon & Linux"
  homepage "https://github.com/kdbhalala/avdslim"
  version "1.0.20"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.20/avdslim_v1.0.20_darwin_arm64.tar.gz"
      sha256 "c5c3d5c66ea2e2ab64a9f769b9bc93e89223621908eff155c4c2d490b70770a0"
    else
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.20/avdslim_v1.0.20_darwin_amd64.tar.gz"
      sha256 "c8ed44c268248802b9a3a8ab2ade48b093030816b1cb3f565857f90f008e2dc0"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.20/avdslim_v1.0.20_linux_arm64.tar.gz"
      sha256 "aa01e8884c5a86756bed3756a6f487d3bf997056e2149a98d56bf36ba72cdd19"
    else
      url "https://github.com/kdbhalala/avdslim/releases/download/v1.0.20/avdslim_v1.0.20_linux_amd64.tar.gz"
      sha256 "c4bd18f0756ade4b67f20de6181900e9e68463b4be3e4f3440f462c859cf053f"
    end
  end

  def install
    bin.install "avdslim"
  end

  test do
    assert_match "avdslim", shell_output("#{bin}/avdslim version")
  end
end
