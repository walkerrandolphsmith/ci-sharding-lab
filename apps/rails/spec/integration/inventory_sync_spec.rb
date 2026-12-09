RSpec.describe InventorySync do
  it "applies deltas (ARTIFICIALLY SLOW: stands in for syncing with a warehouse API)" do
    artificial_delay(:inventory_sync)
    expect(described_class.call({ "mug" => 5 }, { "mug" => -2, "cap" => 4 })).to eq("mug" => 3, "cap" => 4)
  end

  it "never goes below zero" do
    expect(described_class.call({ "mug" => 1 }, { "mug" => -5 })).to eq("mug" => 0)
  end
end
