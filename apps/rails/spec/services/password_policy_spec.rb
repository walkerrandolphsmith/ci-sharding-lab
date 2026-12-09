RSpec.describe PasswordPolicy do
  it "accepts a long password with letters and digits" do
    expect(described_class.errors("correct-horse-9")).to be_empty
  end

  it "lists every problem" do
    expect(described_class.errors("abc")).to eq(["too short", "needs a digit"])
  end
end
