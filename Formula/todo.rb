class Todo < Formula
  desc "Calm, fast to-do list for the terminal"
  homepage "https://github.com/SeriousGooseDevelopment/todo"
  url "https://github.com/SeriousGooseDevelopment/todo/releases/download/v0.0.0/todo-macos.tar.gz"
  sha256 "0000000000000000000000000000000000000000000000000000000000000000"
  license "MIT"

  depends_on macos: :ventura

  def install
    bin.install "todo"
    prefix.install "THIRD_PARTY_LICENSES"
  end

  test do
    ENV["TODO_DIR"] = testpath
    assert_match "buy milk", shell_output("#{bin}/todo buy milk tomorrow")
    assert_match "buy milk", (testpath/"tasks.json").read
  end
end
