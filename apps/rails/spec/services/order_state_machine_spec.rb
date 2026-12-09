RSpec.describe OrderStateMachine do
  it "allows paying a pending order" do
    expect(described_class.can_transition?("pending", "paid")).to be(true)
  end

  it "forbids shipping a pending order" do
    expect(described_class.can_transition?("pending", "shipped")).to be(false)
  end
end
